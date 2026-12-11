package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mã lỗi nghiệp vụ kiểm kho (RFC 7807 code).
const (
	CodeStocktakeNotCounting = "STOCKTAKE_NOT_COUNTING"
	CodeStocktakeNotReview   = "STOCKTAKE_NOT_REVIEW"
	CodeProductOutOfScope    = "PRODUCT_OUT_OF_SCOPE"
	CodeStocktakeScopeBusy   = "STOCKTAKE_SCOPE_BUSY"
)

// StocktakeScope là phạm vi kiểm: all hoặc theo danh mục (gồm danh mục con) / thương hiệu.
type StocktakeScope struct {
	All         bool    `json:"all"`
	CategoryIDs []int64 `json:"category_ids"`
	BrandIDs    []int64 `json:"brand_ids"`
}

// StocktakeProgress là tiến độ đếm: lines = số dòng lô cần đếm (snapshot + lô mới), counted = số dòng đã có kết quả đếm.
type StocktakeProgress struct {
	Lines   int64 `json:"lines"`
	Counted int64 `json:"counted"`
}

// Stocktake là phiên kiểm kho (openapi Stocktake).
type Stocktake struct {
	ID            int64             `json:"id"`
	Code          string            `json:"code"`
	Name          string            `json:"name"`
	Status        string            `json:"status"`
	Scope         json.RawMessage   `json:"scope"`
	UncountedRule string            `json:"uncounted_rule"`
	SnapshotAt    time.Time         `json:"snapshot_at"`
	AdjustmentID  *int64            `json:"adjustment_id"`
	CreatedBy     int64             `json:"created_by"`
	CreatedAt     time.Time         `json:"created_at"`
	AppliedAt     *time.Time        `json:"applied_at"`
	Progress      StocktakeProgress `json:"progress"`
}

// StocktakeInput là body POST /inventory/stocktakes.
type StocktakeInput struct {
	Name  string         `json:"name"`
	Scope StocktakeScope `json:"scope"`
}

// ScanInput là body POST /inventory/stocktakes/{id}/scans.
type ScanInput struct {
	ClientScanID string  `json:"client_scan_id"`
	Barcode      string  `json:"barcode"` // chỉ để truy vết phía client; đơn vị xác định bởi unit_id
	UnitID       int64   `json:"unit_id"`
	BatchID      *int64  `json:"batch_id"`
	BatchCode    string  `json:"batch_code"`
	ExpiryDate   *string `json:"expiry_date"`
	Qty          int64   `json:"qty"`
	DeviceID     string  `json:"device_id"`
}

// ScanResult là tổng đã đếm của lô sau khi ghi.
type ScanResult struct {
	CountID     int64 `json:"count_id"`
	CountedQty  int64 `json:"counted_qty"`
	ExpectedQty int64 `json:"expected_qty"`
}

// VarianceLine là 1 dòng bảng lệch theo lô.
type VarianceLine struct {
	ProductID     int64   `json:"product_id"`
	ProductName   string  `json:"product_name"`
	BatchID       *int64  `json:"batch_id"`
	BatchCode     string  `json:"batch_code"`
	ExpiryDate    *string `json:"expiry_date"`
	QtySnapshot   int64   `json:"qty_snapshot"`
	MovedSince    int64   `json:"moved_since"`
	ExpectedQty   int64   `json:"expected_qty"`
	CountedQty    *int64  `json:"counted_qty"`
	Variance      *int64  `json:"variance"`
	VarianceValue *int64  `json:"variance_value"` // chỉ OWNER (giá vốn)
}

// VarianceSummary tổng hợp toàn phiên (không phụ thuộc filter). Giá trị chỉ OWNER, STAFF nhận 0.
type VarianceSummary struct {
	Lines      int64 `json:"lines"`
	Counted    int64 `json:"counted"`
	OverValue  int64 `json:"over_value"`
	ShortValue int64 `json:"short_value"`
}

// VarianceReport là kết quả GET /variance.
type VarianceReport struct {
	Summary VarianceSummary `json:"summary"`
	Items   []VarianceLine  `json:"items"`

	// NextCursor chỉ có khi gọi với limit/cursor (offset trong danh sách đã lọc).
	NextCursor *string `json:"next_cursor,omitempty"`
}

// scopeProductsSQL trả mảng id sản phẩm thuộc phạm vi; expr là biểu thức jsonb (tham số $n hoặc cột).
// Danh mục được mở rộng xuống danh mục con.
func scopeProductsSQL(expr string) string {
	return `(WITH RECURSIVE cat AS (
	    SELECT c.id FROM categories c WHERE c.id = ANY(ARRAY(SELECT jsonb_array_elements_text((` + expr + `)::jsonb->'category_ids')::int))
	    UNION
	    SELECT c.id FROM categories c JOIN cat ON c.parent_id = cat.id
	  )
	  SELECT sp.id FROM products sp
	   WHERE COALESCE(((` + expr + `)::jsonb->>'all')::boolean, false)
	      OR sp.category_id IN (SELECT id FROM cat)
	      OR sp.brand_id = ANY(ARRAY(SELECT jsonb_array_elements_text((` + expr + `)::jsonb->'brand_ids')::int)))`
}

const stocktakeCols = `st.id, st.code, st.name, st.status::text, st.scope, st.uncounted_rule, st.snapshot_at, st.adjustment_id,
	st.created_by, st.created_at, st.applied_at,
	(SELECT count(*) FROM stocktake_snapshot ss WHERE ss.stocktake_id = st.id)
	  + (SELECT count(*) FROM stocktake_counts c WHERE c.stocktake_id = st.id AND c.batch_id IS NULL),
	(SELECT count(*) FROM stocktake_counts c WHERE c.stocktake_id = st.id)`

func scanStocktake(row pgx.Row) (*Stocktake, error) {
	var s Stocktake
	if err := row.Scan(&s.ID, &s.Code, &s.Name, &s.Status, &s.Scope, &s.UncountedRule, &s.SnapshotAt, &s.AdjustmentID,
		&s.CreatedBy, &s.CreatedAt, &s.AppliedAt, &s.Progress.Lines, &s.Progress.Counted); err != nil {
		return nil, err
	}
	s.SnapshotAt = s.SnapshotAt.UTC()
	s.CreatedAt = s.CreatedAt.UTC()
	if s.AppliedAt != nil {
		t := s.AppliedAt.UTC()
		s.AppliedAt = &t
	}
	return &s, nil
}

func loadStocktake(ctx context.Context, q queryer, id int64) (*Stocktake, error) {
	st, err := scanStocktake(q.QueryRow(ctx, `SELECT `+stocktakeCols+` FROM stocktakes st WHERE st.id=$1`, id))
	if err != nil {
		return nil, notFoundOr(err, "stocktake")
	}
	return st, nil
}

// ListStocktakes liệt kê phiên (mới nhất trước), lọc theo status. limit>0: trả tối đa limit+1 dòng có id < afterID
// (dòng thừa để biết còn trang kế); limit=0: tối đa 200 như cũ.
func (s *Service) ListStocktakes(ctx context.Context, status string, afterID int64, limit int) ([]Stocktake, error) {
	if status != "" && status != "COUNTING" && status != "REVIEW" && status != "APPLIED" && status != "CANCELLED" {
		return nil, fieldErr("status", "must be one of COUNTING, REVIEW, APPLIED, CANCELLED")
	}
	fetch := 200
	if limit > 0 {
		fetch = limit + 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+stocktakeCols+` FROM stocktakes st WHERE ($1 = '' OR st.status::text = $1) AND ($2::bigint = 0 OR st.id < $2) ORDER BY st.id DESC LIMIT $3`, status, afterID, fetch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Stocktake{}
	for rows.Next() {
		st, err := scanStocktake(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *st)
	}
	return out, rows.Err()
}

// GetStocktake trả 1 phiên.
func (s *Service) GetStocktake(ctx context.Context, id int64) (*Stocktake, error) {
	return loadStocktake(ctx, s.pool, id)
}

// CreateStocktake tạo phiên và chụp snapshot tồn theo lô trong phạm vi (1 TX). BR-16: 409 nếu có SP đã thuộc phiên COUNTING khác.
//
// Khóa: advisory lock tuần tự hóa việc tạo phiên (để kiểm tra chồng phạm vi không race), rồi khóa chia sẻ stock_batches
// theo (product_id, expiry_date NULLS LAST, id) để snapshot nhất quán với tồn hiện tại.
func (s *Service) CreateStocktake(ctx context.Context, p auth.Principal, in StocktakeInput) (*Stocktake, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 200 {
		return nil, fieldErr("name", "required, max 200 characters")
	}
	if !in.Scope.All && len(in.Scope.CategoryIDs) == 0 && len(in.Scope.BrandIDs) == 0 {
		return nil, fieldErr("scope", "set all=true or at least one category_ids / brand_ids")
	}
	if len(in.Scope.CategoryIDs) > 200 || len(in.Scope.BrandIDs) > 200 {
		return nil, fieldErr("scope", "too many ids (max 200)")
	}
	if in.Scope.CategoryIDs == nil {
		in.Scope.CategoryIDs = []int64{}
	}
	if in.Scope.BrandIDs == nil {
		in.Scope.BrandIDs = []int64{}
	}
	scopeJSON, err := json.Marshal(in.Scope)
	if err != nil {
		return nil, err
	}
	var out *Stocktake
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('stocktake:create'))`); err != nil {
			return err
		}
		var pids []int64
		rows, err := tx.Query(ctx, `SELECT p.id FROM products p WHERE p.id IN `+scopeProductsSQL("$1::text")+` ORDER BY p.id`, string(scopeJSON))
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			pids = append(pids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(pids) == 0 {
			return fieldErr("scope", "scope matches no products")
		}
		// BR-16: mỗi SP chỉ thuộc 1 phiên COUNTING.
		var conflictCode *string
		err = tx.QueryRow(ctx,
			`SELECT st.code FROM stocktakes st
			  WHERE st.status = 'COUNTING'
			    AND EXISTS (SELECT 1 FROM unnest($1::bigint[]) AS np(id) WHERE np.id IN `+scopeProductsSQL("st.scope")+`)
			  ORDER BY st.id LIMIT 1`, pids).Scan(&conflictCode)
		if err == nil {
			return httpx.Conflict(CodeStocktakeScopeBusy, "Sản phẩm đang được kiểm ở phiên khác",
				"some products in scope are already in COUNTING stocktake "+*conflictCode)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		code, err := nextCode(ctx, tx, "stocktakes", "KK", s.now())
		if err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO stocktakes (code, name, scope, created_by) VALUES ($1,$2,$3::jsonb,$4) RETURNING id`,
			code, in.Name, string(scopeJSON), p.UserID).Scan(&id); err != nil {
			return err
		}
		// Snapshot: khóa chia sẻ các lô theo đúng thứ tự khóa kho, rồi chốt snapshot_at sau khi giữ khóa.
		brows, err := tx.Query(ctx,
			`SELECT id, product_id, qty_on_hand FROM stock_batches
			  WHERE warehouse_id=$1 AND product_id = ANY($2) AND qty_on_hand > 0
			  ORDER BY product_id, expiry_date NULLS LAST, id FOR SHARE`, warehouseID, pids)
		if err != nil {
			return err
		}
		var bIDs, bPIDs, bQty []int64
		for brows.Next() {
			var b, pid, q int64
			if err := brows.Scan(&b, &pid, &q); err != nil {
				brows.Close()
				return err
			}
			bIDs, bPIDs, bQty = append(bIDs, b), append(bPIDs, pid), append(bQty, q)
		}
		brows.Close()
		if err := brows.Err(); err != nil {
			return err
		}
		if len(bIDs) > 0 {
			if _, err := tx.Exec(ctx,
				`INSERT INTO stocktake_snapshot (stocktake_id, batch_id, product_id, qty_snapshot)
				 SELECT $1, b, p, q FROM unnest($2::bigint[], $3::bigint[], $4::int[]) AS t(b, p, q)`,
				id, bIDs, bPIDs, bQty); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE stocktakes SET snapshot_at = clock_timestamp() WHERE id=$1`, id); err != nil {
			return err
		}
		out, err = loadStocktake(ctx, tx, id)
		return err
	})
	return out, err
}

// RecordScan ghi 1 lần đếm (idempotent theo client_scan_id), cộng dồn theo (SP, lô, HSD); qty âm = hoàn tác.
func (s *Service) RecordScan(ctx context.Context, p auth.Principal, stID int64, in ScanInput) (*ScanResult, error) {
	cs, err := uuid.Parse(in.ClientScanID)
	if err != nil {
		return nil, fieldErr("client_scan_id", "must be a UUID")
	}
	if in.UnitID <= 0 {
		return nil, fieldErr("unit_id", "required")
	}
	if in.Qty == 0 || in.Qty > maxQty || in.Qty < -maxQty {
		return nil, fieldErr("qty", fmt.Sprintf("must be non-zero, |qty| <= %d", maxQty))
	}
	if len(in.DeviceID) > 64 {
		return nil, fieldErr("device_id", "too long (max 64)")
	}
	if len(in.Barcode) > 64 {
		return nil, fieldErr("barcode", "too long (max 64)")
	}
	var out *ScanResult
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		// Tuần tự hóa các request cùng client_scan_id: request sau thấy bản ghi của request trước.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "scan:"+cs.String()); err != nil {
			return err
		}
		var prevCount, prevST int64
		err := tx.QueryRow(ctx,
			`SELECT sc.count_id, c.stocktake_id FROM stocktake_scans sc JOIN stocktake_counts c ON c.id = sc.count_id
			  WHERE sc.client_scan_id=$1`, cs).Scan(&prevCount, &prevST)
		if err == nil {
			if prevST != stID {
				return httpx.Conflict(httpx.CodeIdempotencyConflict, "client_scan_id đã dùng", "client_scan_id belongs to another stocktake")
			}
			out, err = loadScanResult(ctx, tx, prevCount)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		var status, scope string
		if err := tx.QueryRow(ctx, `SELECT status::text, scope::text FROM stocktakes WHERE id=$1 FOR SHARE`, stID).Scan(&status, &scope); err != nil {
			return notFoundOr(err, "stocktake")
		}
		if status != "COUNTING" {
			return httpx.Conflict(CodeStocktakeNotCounting, "Phiên kiểm không ở trạng thái đang đếm", "stocktake is "+status)
		}
		var pid, factor int64
		var track bool
		if err := tx.QueryRow(ctx,
			`SELECT u.product_id, u.factor, p.track_expiry FROM product_units u JOIN products p ON p.id = u.product_id WHERE u.id=$1`, in.UnitID).
			Scan(&pid, &factor, &track); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fieldErr("unit_id", "unit not found")
			}
			return err
		}
		var inScope bool
		if err := tx.QueryRow(ctx, `SELECT $2::bigint IN `+scopeProductsSQL("$1::text"), scope, pid).Scan(&inScope); err != nil {
			return err
		}
		if !inScope {
			return httpx.Conflict(CodeProductOutOfScope, "Sản phẩm ngoài phạm vi kiểm", "product is not in the stocktake scope")
		}
		base := in.Qty * factor
		if base > math.MaxInt32 || base < -math.MaxInt32 {
			return fieldErr("qty", "out of range")
		}

		// Xác định lô: theo batch_id, hoặc theo (mã lô, HSD).
		var code string
		var exp *time.Time
		if in.BatchID != nil {
			var bpid int64
			if err := tx.QueryRow(ctx, `SELECT product_id, batch_code, expiry_date FROM stock_batches WHERE id=$1`, *in.BatchID).Scan(&bpid, &code, &exp); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fieldErr("batch_id", "batch not found")
				}
				return err
			}
			if bpid != pid {
				return fieldErr("batch_id", "does not match unit's product")
			}
		} else {
			if track && strings.TrimSpace(in.BatchCode) == "" {
				return fieldErr("batch_code", "required for a new batch of products with track_expiry")
			}
			code, err = normBatchCode("batch_code", in.BatchCode)
			if err != nil {
				return err
			}
			e, err := parseDate("expiry_date", in.ExpiryDate)
			if err != nil {
				return err
			}
			// HSD quá khứ được phép khi kiểm kê (thấy hàng đã hết hạn).
			exp, err = checkExpiry("expiry_date", track, e, s.Today(), true)
			if err != nil {
				return err
			}
		}
		// Lô thuộc snapshot thì cộng vào dòng snapshot; ngược lại là lô mới (batch_id NULL).
		var snapBatch *int64
		var sb int64
		err = tx.QueryRow(ctx,
			`SELECT b.id FROM stocktake_snapshot ss JOIN stock_batches b ON b.id = ss.batch_id
			  WHERE ss.stocktake_id=$1 AND b.product_id=$2 AND b.batch_code=$3 AND b.expiry_date IS NOT DISTINCT FROM $4::date`,
			stID, pid, code, exp).Scan(&sb)
		switch {
		case err == nil:
			snapBatch = &sb
		case errors.Is(err, pgx.ErrNoRows):
		default:
			return err
		}

		expKey := ""
		if exp != nil {
			expKey = exp.Format(dateLayout)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`,
			fmt.Sprintf("stc:%d:%d:%s:%s", stID, pid, code, expKey)); err != nil {
			return err
		}
		var countID, counted int64
		err = tx.QueryRow(ctx,
			`SELECT id, counted_qty FROM stocktake_counts
			  WHERE stocktake_id=$1 AND product_id=$2 AND batch_code=$3 AND expiry_date IS NOT DISTINCT FROM $4::date FOR UPDATE`,
			stID, pid, code, exp).Scan(&countID, &counted)
		switch {
		case err == nil:
			if counted+base < 0 {
				return fieldErr("qty", "undo exceeds the counted quantity")
			}
			if counted+base > math.MaxInt32 {
				return fieldErr("qty", "counted quantity out of range")
			}
			if _, err := tx.Exec(ctx,
				`UPDATE stocktake_counts SET counted_qty = counted_qty + $2, batch_id = COALESCE(batch_id, $3), updated_at = now() WHERE id=$1`,
				countID, base, snapBatch); err != nil {
				return err
			}
		case errors.Is(err, pgx.ErrNoRows):
			if base < 0 {
				return fieldErr("qty", "nothing counted to undo")
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO stocktake_counts (stocktake_id, product_id, batch_id, batch_code, expiry_date, counted_qty)
				 VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, stID, pid, snapBatch, code, exp, base).Scan(&countID); err != nil {
				return err
			}
		default:
			return err
		}
		var dev *string
		if in.DeviceID != "" {
			dev = &in.DeviceID
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO stocktake_scans (count_id, unit_id, qty, base_qty, device_id, scanned_by, client_scan_id)
			 VALUES ($1,$2,$3,$4,$5,$6,$7)`, countID, in.UnitID, in.Qty, base, dev, p.UserID, cs); err != nil {
			return err
		}
		out, err = loadScanResult(ctx, tx, countID)
		return err
	})
	return out, err
}

func loadScanResult(ctx context.Context, q queryer, countID int64) (*ScanResult, error) {
	var r ScanResult
	var stID int64
	var batchID *int64
	if err := q.QueryRow(ctx, `SELECT id, counted_qty, stocktake_id, batch_id FROM stocktake_counts WHERE id=$1`, countID).
		Scan(&r.CountID, &r.CountedQty, &stID, &batchID); err != nil {
		return nil, err
	}
	if batchID != nil {
		err := q.QueryRow(ctx, `SELECT expected_qty FROM v_stocktake_variance WHERE stocktake_id=$1 AND batch_id=$2`, stID, *batchID).Scan(&r.ExpectedQty)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return &r, nil
}

// SubmitStocktake: COUNTING -> REVIEW (khóa đếm). Gọi lại khi đã REVIEW trả 200 như cũ.
func (s *Service) SubmitStocktake(ctx context.Context, id int64) (*Stocktake, error) {
	var out *Stocktake
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status::text FROM stocktakes WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
			return notFoundOr(err, "stocktake")
		}
		switch status {
		case "COUNTING":
			if _, err := tx.Exec(ctx, `UPDATE stocktakes SET status='REVIEW' WHERE id=$1`, id); err != nil {
				return err
			}
		case "REVIEW":
		default:
			return httpx.Conflict(CodeStocktakeNotCounting, "Phiên kiểm không ở trạng thái đang đếm", "stocktake is "+status)
		}
		var err error
		out, err = loadStocktake(ctx, tx, id)
		return err
	})
	return out, err
}

// Variance trả bảng lệch theo lô (BR-16): dự kiến = snapshot + biến động sau snapshot. Lô mới phát hiện có dự kiến 0.
// canSeeCost=false (STAFF) thì ẩn giá trị tiền.
func (s *Service) Variance(ctx context.Context, id int64, filter string, canSeeCost bool) (*VarianceReport, error) {
	return s.VariancePage(ctx, id, filter, canSeeCost, httpx.Page{})
}

// VariancePage như Variance nhưng chỉ giữ cửa sổ dòng theo pg (cursor = offset trong danh sách đã lọc);
// summary vẫn tính trên toàn phiên.
func (s *Service) VariancePage(ctx context.Context, id int64, filter string, canSeeCost bool, pg httpx.Page) (*VarianceReport, error) {
	switch filter {
	case "", "all", "over", "short", "uncounted", "matched":
	default:
		return nil, fieldErr("filter", "must be one of all, over, short, uncounted, matched")
	}
	if _, err := loadStocktake(ctx, s.pool, id); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT product_id, product_name, batch_id, batch_code, expiry_date, qty_snapshot, moved_since, expected_qty, counted_qty, unit_cost
		   FROM (
		     SELECT v.product_id, p.name AS product_name, v.batch_id, v.batch_code, v.expiry_date, v.qty_snapshot::bigint, v.moved_since::bigint,
		            v.expected_qty::bigint, v.counted_qty::bigint, v.unit_cost
		       FROM v_stocktake_variance v JOIN products p ON p.id = v.product_id WHERE v.stocktake_id = $1
		     UNION ALL
		     SELECT c.product_id, p.name, NULL::bigint, c.batch_code, c.expiry_date, 0, 0, 0, c.counted_qty::bigint,
		            COALESCE((SELECT b.unit_cost FROM stock_batches b WHERE b.product_id = c.product_id
		                       AND b.batch_code = c.batch_code AND b.expiry_date IS NOT DISTINCT FROM c.expiry_date),
		                     (SELECT b.unit_cost FROM stock_batches b WHERE b.product_id = c.product_id ORDER BY b.id DESC LIMIT 1), 0)
		       FROM stocktake_counts c JOIN products p ON p.id = c.product_id
		      WHERE c.stocktake_id = $1 AND c.batch_id IS NULL
		   ) t
		  ORDER BY product_name, product_id, expiry_date NULLS LAST, batch_code`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rep := &VarianceReport{Items: []VarianceLine{}}
	for rows.Next() {
		var l VarianceLine
		var exp *time.Time
		var cost int64
		if err := rows.Scan(&l.ProductID, &l.ProductName, &l.BatchID, &l.BatchCode, &exp, &l.QtySnapshot, &l.MovedSince, &l.ExpectedQty, &l.CountedQty, &cost); err != nil {
			return nil, err
		}
		l.ExpiryDate = fmtDate(exp)
		rep.Summary.Lines++
		kind := "uncounted"
		if l.CountedQty != nil {
			rep.Summary.Counted++
			v := *l.CountedQty - l.ExpectedQty
			l.Variance = &v
			if canSeeCost {
				vv := v * cost
				l.VarianceValue = &vv
				if vv > 0 {
					rep.Summary.OverValue += vv
				} else {
					rep.Summary.ShortValue += -vv
				}
			}
			switch {
			case v > 0:
				kind = "over"
			case v < 0:
				kind = "short"
			default:
				kind = "matched"
			}
		}
		if filter == "" || filter == "all" || filter == kind {
			rep.Items = append(rep.Items, l)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lo, hi, next := pg.Window(len(rep.Items))
	rep.Items = rep.Items[lo:hi]
	rep.NextCursor = next
	return rep, nil
}

type applyTarget struct {
	productID int64
	batchID   *int64
	code      string
	exp       *time.Time
	actual    int64
}

// ApplyStocktake: REVIEW -> APPLIED. Sinh stock_adjustments(kind=STOCKTAKE, COMPLETED), đưa từng lô về số đếm,
// ghi stock_movements (ADJUST) và cập nhật product_stock — 1 TX, khóa theo thứ tự product_stock -> stock_batches
// (product_id, expiry_date NULLS LAST, id). Gọi lại khi đã APPLIED trả kết quả cũ (không tác động lần 2).
// uncounted_rule rỗng = dùng giá trị đã lưu của phiên.
func (s *Service) ApplyStocktake(ctx context.Context, p auth.Principal, id int64, rule string, ip *netip.Addr) (*Stocktake, error) {
	if rule != "" && rule != "KEEP" && rule != "ZERO" {
		return nil, fieldErr("uncounted_rule", "must be KEEP or ZERO")
	}
	var out *Stocktake
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status, name, code, stored string
		if err := tx.QueryRow(ctx, `SELECT status::text, name, code, uncounted_rule FROM stocktakes WHERE id=$1 FOR UPDATE`, id).
			Scan(&status, &name, &code, &stored); err != nil {
			return notFoundOr(err, "stocktake")
		}
		if status == "APPLIED" {
			var err error
			out, err = loadStocktake(ctx, tx, id)
			return err
		}
		if status != "REVIEW" {
			return httpx.Conflict(CodeStocktakeNotReview, "Phiên kiểm chưa ở trạng thái chờ duyệt", "stocktake is "+status+", submit it first")
		}
		if rule == "" {
			rule = stored
		}

		var targets []applyTarget
		rows, err := tx.Query(ctx,
			`SELECT ss.product_id, b.id, b.batch_code, b.expiry_date, c.counted_qty
			   FROM stocktake_snapshot ss
			   JOIN stock_batches b ON b.id = ss.batch_id
			   LEFT JOIN stocktake_counts c ON c.stocktake_id = ss.stocktake_id AND c.batch_id = ss.batch_id
			  WHERE ss.stocktake_id=$1`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var t applyTarget
			var bid int64
			var counted *int64
			if err := rows.Scan(&t.productID, &bid, &t.code, &t.exp, &counted); err != nil {
				rows.Close()
				return err
			}
			t.batchID = &bid
			switch {
			case counted != nil:
				t.actual = *counted
			case rule == "ZERO":
				t.actual = 0
			default:
				continue // KEEP: lô chưa đếm giữ nguyên
			}
			targets = append(targets, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		nrows, err := tx.Query(ctx,
			`SELECT c.product_id, c.batch_code, c.expiry_date, c.counted_qty FROM stocktake_counts c
			  WHERE c.stocktake_id=$1 AND c.batch_id IS NULL`, id)
		if err != nil {
			return err
		}
		for nrows.Next() {
			var t applyTarget
			if err := nrows.Scan(&t.productID, &t.code, &t.exp, &t.actual); err != nil {
				nrows.Close()
				return err
			}
			targets = append(targets, t)
		}
		nrows.Close()
		if err := nrows.Err(); err != nil {
			return err
		}
		// Lô mới đếm được có thể đã tồn tại (nhập sau snapshot): gắn vào lô đó.
		for i := range targets {
			t := &targets[i]
			if t.batchID != nil {
				continue
			}
			var bid int64
			err := tx.QueryRow(ctx,
				`SELECT id FROM stock_batches WHERE warehouse_id=$1 AND product_id=$2 AND batch_code=$3 AND expiry_date IS NOT DISTINCT FROM $4::date`,
				warehouseID, t.productID, t.code, t.exp).Scan(&bid)
			if err == nil {
				t.batchID = &bid
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		sort.SliceStable(targets, func(i, j int) bool {
			a, b := targets[i], targets[j]
			if a.productID != b.productID {
				return a.productID < b.productID
			}
			if (a.exp == nil) != (b.exp == nil) {
				return b.exp == nil // NULL cuối
			}
			if a.exp != nil && !a.exp.Equal(*b.exp) {
				return a.exp.Before(*b.exp)
			}
			var ai, bi int64
			if a.batchID != nil {
				ai = *a.batchID
			}
			if b.batchID != nil {
				bi = *b.batchID
			}
			if ai != bi {
				return ai < bi
			}
			return a.code < b.code
		})
		pids := make([]int64, len(targets))
		for i, t := range targets {
			pids[i] = t.productID
		}

		adjCode, err := nextCode(ctx, tx, "stock_adjustments", "DC", s.now())
		if err != nil {
			return err
		}
		var adjID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO stock_adjustments (code, kind, status, reason, created_by, approved_by, completed_at)
			 VALUES ($1,'STOCKTAKE','COMPLETED',$2,$3,$3,now()) RETURNING id`,
			adjCode, "Kiểm kho "+code+": "+name, p.UserID).Scan(&adjID); err != nil {
			return err
		}
		if err := lockProductStock(ctx, tx, pids); err != nil {
			return err
		}
		perProduct := map[int64]int64{}
		lines := 0
		for _, t := range targets {
			var batchID, cur int64
			if t.batchID != nil {
				batchID = *t.batchID
				err = tx.QueryRow(ctx, `SELECT qty_on_hand FROM stock_batches WHERE id=$1 FOR UPDATE`, batchID).Scan(&cur)
			} else {
				err = tx.QueryRow(ctx,
					`SELECT id, qty_on_hand FROM stock_batches
					  WHERE warehouse_id=$1 AND product_id=$2 AND batch_code=$3 AND expiry_date IS NOT DISTINCT FROM $4::date FOR UPDATE`,
					warehouseID, t.productID, t.code, t.exp).Scan(&batchID, &cur)
				if errors.Is(err, pgx.ErrNoRows) {
					if t.actual == 0 {
						continue
					}
					// Lô mới: giá vốn tạm = giá vốn lô gần nhất của SP (0 nếu chưa từng nhập); chủ shop chỉnh sau.
					var cost int64
					cerr := tx.QueryRow(ctx, `SELECT unit_cost FROM stock_batches WHERE product_id=$1 ORDER BY id DESC LIMIT 1`, t.productID).Scan(&cost)
					if cerr != nil && !errors.Is(cerr, pgx.ErrNoRows) {
						return cerr
					}
					err = tx.QueryRow(ctx,
						`INSERT INTO stock_batches (warehouse_id, product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand)
						 VALUES ($1,$2,$3,$4,$5,$6,0) RETURNING id`,
						warehouseID, t.productID, t.code, t.exp, cost, t.actual).Scan(&batchID)
					cur = 0
				}
			}
			if err != nil {
				return notFoundOr(err, "batch")
			}
			delta := t.actual - cur
			if delta == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_batches SET qty_on_hand=$2 WHERE id=$1`, batchID, t.actual); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by)
				 VALUES ($1,$2,'ADJUST',$3,'adjustment',$4,$5)`, batchID, t.productID, delta, adjID, p.UserID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_adjustment_items (adjustment_id, batch_id, product_id, batch_code, expiry_date, system_qty, actual_qty)
				 VALUES ($1,$2,$3,$4,$5,$6,$7)`, adjID, batchID, t.productID, t.code, t.exp, cur, t.actual); err != nil {
				return err
			}
			perProduct[t.productID] += delta
			lines++
		}
		for _, pid := range uniqSorted(pids) {
			if d := perProduct[pid]; d != 0 {
				if _, err := tx.Exec(ctx,
					`UPDATE product_stock SET qty_on_hand = qty_on_hand + $3, updated_at = now() WHERE product_id=$1 AND warehouse_id=$2`,
					pid, warehouseID, d); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE stocktakes SET status='APPLIED', uncounted_rule=$2, adjustment_id=$3, approved_by=$4, applied_at=now() WHERE id=$1`,
			id, rule, adjID, p.UserID); err != nil {
			return err
		}
		after, _ := json.Marshal(map[string]any{"adjustment_id": adjID, "lines": lines, "uncounted_rule": rule})
		var ipArg any
		if ip != nil {
			ipArg = ip.String()
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,'stocktake.apply','stocktake',$2,$3::jsonb,$4::inet)`,
			p.UserID, id, string(after), ipArg); err != nil {
			return err
		}
		out, err = loadStocktake(ctx, tx, id)
		return err
	})
	return out, err
}

// ---------------------------------------------------------------- HTTP

func (h *Handler) mountStocktakes(inv chi.Router) {
	inv.Group(func(g chi.Router) {
		g.Use(auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.Get("/stocktakes", httpx.Handle(h.ListStocktakes))
		g.Post("/stocktakes", httpx.Handle(h.CreateStocktake))
		g.Get("/stocktakes/{id}", httpx.Handle(h.GetStocktake))
		g.Post("/stocktakes/{id}/scans", httpx.Handle(h.RecordScan))
		g.Get("/stocktakes/{id}/variance", httpx.Handle(h.StocktakeVariance))
		g.Post("/stocktakes/{id}/submit", httpx.Handle(h.SubmitStocktake))
	})
	inv.Group(func(g chi.Router) {
		g.Use(auth.RequireRole(auth.RoleOwner))
		if h.Idem != nil {
			g.Use(h.idemPerUser("inventory.stocktake.apply"))
		}
		g.Post("/stocktakes/{id}/apply", httpx.Handle(h.ApplyStocktake))
	})
	inv.With(auth.RequireRole(auth.RoleOwner)).Post("/stocktakes/{id}/cancel", httpx.Handle(h.CancelStocktake))
}

func (h *Handler) idemPerUser(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := auth.FromContext(r.Context())
			h.Idem.Middleware(scope+":"+strconv.FormatInt(p.UserID, 10))(next).ServeHTTP(w, r)
		})
	}
}

func (h *Handler) ListStocktakes(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	pg, err := httpx.ParsePage(q, 200, 200)
	if err != nil {
		return err
	}
	limit := 0
	if pg.Paged {
		limit = pg.Limit
	}
	items, err := h.Svc.ListStocktakes(r.Context(), q.Get("status"), pg.After, limit)
	if err != nil {
		return err
	}
	var next *string
	if pg.Paged {
		var keep int
		keep, next = pg.Trim(len(items), func(i int) int64 { return items[i].ID })
		items = items[:keep]
	}
	httpx.WritePage(w, items, next)
	return nil
}

func (h *Handler) CreateStocktake(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in StocktakeInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	st, err := h.Svc.CreateStocktake(r.Context(), p, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, st)
	return nil
}

func (h *Handler) GetStocktake(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	st, err := h.Svc.GetStocktake(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, st)
	return nil
}

func (h *Handler) RecordScan(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in ScanInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	res, err := h.Svc.RecordScan(r.Context(), p, id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) StocktakeVariance(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	pg, err := httpx.ParsePage(r.URL.Query(), 200, 500)
	if err != nil {
		return err
	}
	rep, err := h.Svc.VariancePage(r.Context(), id, r.URL.Query().Get("filter"), canSeeCost(p.Role), pg)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
	return nil
}

func (h *Handler) SubmitStocktake(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	st, err := h.Svc.SubmitStocktake(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, st)
	return nil
}

func (h *Handler) ApplyStocktake(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		UncountedRule string `json:"uncounted_rule"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	var ip *netip.Addr
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		x := a.Addr()
		ip = &x
	}
	st, err := h.Svc.ApplyStocktake(r.Context(), p, id, in.UncountedRule, ip)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, st)
	return nil
}

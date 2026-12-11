package einvoice

import (
	"context"
	"fmt"
	"sync"
)

// Mock là Provider giả cho dev/test: thành công ngay, có thể cấu hình lỗi.
type Mock struct {
	mu        sync.Mutex
	seq       int
	byRef     map[string]*mockInv
	SubmitErr error // trả cho mọi Submit nếu khác nil
	CheckErr  error
	// PendingChecks: số lần Check trả "đang xử lý" trước khi thành công.
	PendingChecks int
	FailWith      *ProviderError // Check trả thất bại cuối
	QuotaLeft     int64
	Submitted     []SubmitReq
}

type mockInv struct {
	no      int
	checks  int
	req     SubmitReq
	tracked string
}

// NewMock tạo Mock còn quota lớn.
func NewMock() *Mock { return &Mock{byRef: map[string]*mockInv{}, QuotaLeft: 100000} }

func (m *Mock) Name() string { return "mock" }

func (m *Mock) Submit(_ context.Context, req SubmitReq) (Handle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.SubmitErr != nil {
		return Handle{}, m.SubmitErr
	}
	if _, ok := m.byRef[req.Reference]; ok {
		return Handle{}, ErrDuplicate
	}
	m.seq++
	inv := &mockInv{no: m.seq, req: req, tracked: fmt.Sprintf("trk-%d", m.seq)}
	m.byRef[req.Reference] = inv
	m.Submitted = append(m.Submitted, req)
	return Handle{Stage: "create", Tracking: inv.tracked}, nil
}

func (m *Mock) find(tracking string) *mockInv {
	for _, v := range m.byRef {
		if v.tracked == tracking {
			return v
		}
	}
	return nil
}

func (m *Mock) result(inv *mockInv, ref string) Result {
	return Result{Done: true, InvoiceNo: fmt.Sprintf("%07d", inv.no), Series: "C26MAA",
		LookupURL: "https://mock.invalid/tra-cuu/" + ref, PDFURL: "https://mock.invalid/pdf/" + ref}
}

func (m *Mock) Check(_ context.Context, h *Handle, req SubmitReq) (Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.CheckErr != nil {
		return Result{}, m.CheckErr
	}
	inv := m.find(h.Tracking)
	if inv == nil {
		return Result{Done: true, Failed: true, Code: CodeInvalid, Message: "tracking không tồn tại"}, nil
	}
	inv.checks++
	if inv.checks <= m.PendingChecks {
		return Result{}, nil
	}
	if m.FailWith != nil {
		return Result{Done: true, Failed: true, Code: m.FailWith.Code, Message: m.FailWith.Message}, nil
	}
	return m.result(inv, req.Reference), nil
}

func (m *Mock) Lookup(_ context.Context, reference string) (Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.byRef[reference]
	if !ok {
		return Result{}, nil
	}
	return m.result(inv, reference), nil
}

func (m *Mock) Quota(context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.QuotaLeft, nil
}

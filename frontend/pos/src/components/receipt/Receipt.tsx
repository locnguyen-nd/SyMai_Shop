import { createPortal } from 'react-dom'
import { formatDateTime, formatVND } from '../../lib/format'
import { PAPER, SHOP_RECEIPT, type PaperSize } from './config'
import { QrImage } from './QrImage'
import type { ReceiptData } from './receiptData'

function ReceiptRow({ l, r, strong, small }: { l: string; r: string; strong?: boolean; small: boolean }) {
  return (
    <div className={`flex justify-between gap-2 ${strong ? 'font-bold' : ''}`} style={strong ? { fontSize: small ? 13 : 14, lineHeight: '20px' } : undefined}>
      <span>{l}</span>
      <span className="tabular-nums">{r}</span>
    </div>
  )
}

/**
 * Hóa đơn K80/K58 gọn (tiết kiệm giấy/mực, đen trắng): tên shop + địa chỉ + SĐT, số HĐ/giờ trên 1 dòng, tên hàng 1 dòng riêng
 * rồi đơn giá | SL | thành tiền (giá gốc gạch ngang khi giảm), TỔNG đậm cỡ lớn, CHỈ 1 QR theo phương thức
 * (chưa trả -> VietQR; đã trả -> Zalo shop + dòng chữ website). Bản máy in nhiệt/ảnh/PDF do server vẽ cùng bố cục.
 * - `<Receipt>`: bản xem trên màn hình.
 * - `<PrintReceipt>`: gắn vào <body> và chỉ nó được in (CSS @page + ẩn phần còn lại của trang).
 */
export function Receipt({ data, paper = 'K80', className }: { data: ReceiptData; paper?: PaperSize; className?: string }) {
  const w = PAPER[paper]
  const small = paper === 'K58'
  const dash = <div className="my-1 border-t border-dashed border-black" />
  const site = SHOP_RECEIPT.websiteUrl.replace(/^https?:\/\//, '')
  return (
    <section
      aria-label={`Hóa đơn ${paper}`}
      data-testid="receipt"
      className={`receipt bg-white text-black ${className ?? ''}`}
      style={{
        width: `${w.bodyMm}mm`,
        fontFamily: "'Roboto', ui-sans-serif, Arial, sans-serif",
        fontSize: small ? 10.5 : 11.5,
        lineHeight: '14px',
        padding: '2mm 0',
        color: '#000',
      }}
    >
      <div className="text-center">
        <b style={{ fontSize: small ? 14 : 16, lineHeight: '20px' }}>{SHOP_RECEIPT.name}</b>
        <br />
        {SHOP_RECEIPT.address}
        <br />
        ĐT/Zalo: {SHOP_RECEIPT.hotline}
      </div>
      {dash}
      <div className="text-center font-bold">HÓA ĐƠN BÁN HÀNG</div>
      <ReceiptRow small={small} l={data.code} r={formatDateTime(data.createdAt)} />
      <div>
        TN: {data.cashier}
        {data.customerName ? ` · KH: ${data.customerName}` : ''}
      </div>
      {dash}
      <div className="grid grid-cols-[1fr_auto_1fr] gap-x-1">
        <span>Đơn giá</span>
        <span>SL</span>
        <span className="text-right">Thành tiền</span>
      </div>
      {data.lines.map((l, i) => (
        <div key={i}>
          <div className="font-bold">{l.name}</div>
          <div className="grid grid-cols-[1fr_auto_1fr] items-baseline gap-x-1 tabular-nums">
            <span>{formatVND(l.unitPrice)}</span>
            <span>
              {l.qty} {l.unit}
            </span>
            <span className="text-right">
              {l.discount > 0 && <s className="mr-1 font-normal">{formatVND(l.unitPrice * l.qty)}</s>}
              <b>{formatVND(l.lineTotal)}</b>
            </span>
          </div>
        </div>
      ))}
      {(data.gifts?.length ?? 0) > 0 && (
        <div data-testid="receipt-gifts">
          {dash}
          <div className="text-center font-bold">QUÀ TẶNG</div>
          {data.gifts!.map((g, i) => (
            <ReceiptRow key={i} small={small} l={g.name} r={`${g.qty} ${g.unit}`} />
          ))}
        </div>
      )}
      {dash}
      <ReceiptRow small={small} l="Tiền hàng" r={formatVND(data.subtotal)} />
      {data.discount > 0 && <ReceiptRow small={small} l="Giảm giá / voucher" r={`-${formatVND(data.discount)}`} />}
      <div className="flex items-baseline justify-between font-bold" style={{ fontSize: small ? 15 : 18, lineHeight: '24px' }}>
        <span>TỔNG CỘNG</span>
        <span className="tabular-nums">{formatVND(data.total)}đ</span>
      </div>
      {data.cashReceived != null && <ReceiptRow small={small} l="Khách đưa" r={formatVND(data.cashReceived)} />}
      {data.cashReceived != null && <ReceiptRow small={small} l="Tiền thừa" r={formatVND(data.change)} strong />}
      {data.transfer > 0 && <ReceiptRow small={small} l="Chuyển khoản" r={formatVND(data.transfer)} />}
      {data.debt > 0 && <ReceiptRow small={small} l="Ghi nợ" r={formatVND(data.debt)} strong />}
      {data.debtBefore != null && data.debtAfter != null && (data.debtBefore > 0 || data.debt > 0) && (
        <ReceiptRow small={small} l="Nợ cũ / Nợ mới" r={`${formatVND(data.debtBefore)}/${formatVND(data.debtAfter)}`} />
      )}
      {dash}
      {data.payQr ? (
        <div className="text-center" data-testid="receipt-payqr">
          <b>Quét mã để chuyển khoản {formatVND(data.payQr.amount)}đ</b>
          <div className="flex justify-center">
            <QrImage value={data.payQr.payload} size={small ? 110 : 150} label="QR thanh toán VietQR" />
          </div>
          Nội dung: <b>{data.payQr.content}</b>
          {data.payQr.account && (
            <>
              <br />
              {data.payQr.account}
            </>
          )}
        </div>
      ) : (
        <div className="text-center">
          <div className="flex justify-center">
            <QrImage value={SHOP_RECEIPT.zaloUrl} size={small ? 100 : 130} label="QR Zalo shop" />
          </div>
          Quét Zalo shop để đặt hàng lần sau
        </div>
      )}
      <div className="text-center">{site}</div>
      {data.einvoice && (
        <div className="mt-1 text-center" data-testid="receipt-einvoice">
          {dash}
          <b>HĐĐT {data.einvoice.series} {data.einvoice.no}</b>
          {data.einvoice.lookupUrl && (
            <>
              <br />
              Quét QR để tra cứu hóa đơn
              <div className="flex justify-center">
                <QrImage value={data.einvoice.lookupUrl} size={w.qrPx} label="QR tra cứu hóa đơn" />
              </div>
            </>
          )}
        </div>
      )}
      {data.wheelInvite && (
        <div className="mt-1 text-center" data-testid="receipt-wheel">
          {dash}
          <b>QUAY VÒNG QUAY MAY MẮN</b>
          <br />
          Quét QR trong 24 giờ để nhận quà
          <div className="flex justify-center">
            <QrImage value={data.wheelInvite.url} size={w.qrPx} label="QR vòng quay may mắn" />
          </div>
        </div>
      )}
      <div className="mt-1 text-center font-bold">Cảm ơn quý khách!</div>
    </section>
  )
}

/** In qua trình duyệt: @page theo khổ giấy; chỉ #print-receipt hiển thị khi in (không hộp thoại tuỳ chỉnh). */
export function PrintReceipt({ data, paper }: { data: ReceiptData; paper: PaperSize }) {
  const w = PAPER[paper]
  return createPortal(
    <div id="print-receipt" className="print-receipt-root">
      <style>{`
        .print-receipt-root { position: fixed; left: -10000px; top: 0; }
        @page { size: ${w.pageMm}mm auto; margin: 0; }
        @media print {
          body > *:not(.print-receipt-root) { display: none !important; }
          html, body { margin: 0 !important; padding: 0 !important; background: #fff !important; width: ${w.bodyMm}mm; }
          .print-receipt-root { position: static !important; display: block !important; width: ${w.bodyMm}mm; margin: 0 auto; }
        }
      `}</style>
      <Receipt data={data} paper={paper} />
    </div>,
    document.body,
  )
}

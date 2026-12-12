import type React from 'react'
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

/** Thanh nền đen chữ trắng (tiêu đề, TỔNG): tương phản tối đa cho máy in nhiệt. */
function Bar({ children, size }: { children: React.ReactNode; size: number }) {
  return (
    <div style={{ background: '#000', color: '#fff', fontWeight: 700, fontSize: size, lineHeight: 1.3, padding: '3px 6px', margin: '4px 0', printColorAdjust: 'exact', WebkitPrintColorAdjust: 'exact' }}>
      {children}
    </div>
  )
}

/**
 * Hóa đơn K80/K58 (đen trắng, tương phản cao): logo + tên shop, thanh tiêu đề, thông tin đơn, hàng hóa đánh số,
 * thanh TỔNG CỘNG nổi bật, QR đặt hàng (website + Zalo) ở chân. Bản máy in nhiệt/ảnh/PDF do server vẽ cùng bố cục.
 * - `<Receipt>`: bản xem trên màn hình.
 * - `<PrintReceipt>`: gắn vào <body> và chỉ nó được in (CSS @page + ẩn phần còn lại của trang).
 */
export function Receipt({ data, paper = 'K80', className }: { data: ReceiptData; paper?: PaperSize; className?: string }) {
  const w = PAPER[paper]
  const small = paper === 'K58'
  const rule = <div className="my-1.5 border-t-[2px] border-solid border-black" />
  const dash = <div className="my-1.5 border-t border-dashed border-black" />
  return (
    <section
      aria-label={`Hóa đơn ${paper}`}
      data-testid="receipt"
      className={`receipt bg-white text-black ${className ?? ''}`}
      style={{
        width: `${w.bodyMm}mm`,
        fontFamily: "'Roboto', 'Roboto Mono', ui-sans-serif, Arial, sans-serif",
        fontSize: small ? 11 : 12.5,
        lineHeight: '17px',
        padding: '4mm 0',
        color: '#000',
      }}
    >
      <div className="text-center">
        <img src="/receipt-logo.png" alt="" width={small ? 90 : 120} height={small ? 90 : 120} style={{ display: 'block', margin: '0 auto 4px', imageRendering: 'pixelated' }} />
        <b style={{ fontSize: small ? 16 : 19, lineHeight: '24px' }}>{SHOP_RECEIPT.name}</b>
        <br />
        {SHOP_RECEIPT.tagline}
        <br />
        {SHOP_RECEIPT.address}
        <br />
        <b>ĐT / Zalo: {SHOP_RECEIPT.hotline}</b>
      </div>
      <Bar size={small ? 14 : 16}>
        <div className="text-center">HÓA ĐƠN BÁN HÀNG</div>
      </Bar>
      <ReceiptRow small={small} l="Số HĐ" r={data.code} strong />
      <ReceiptRow small={small} l="Ngày" r={formatDateTime(data.createdAt)} />
      <ReceiptRow small={small} l="Thu ngân" r={data.cashier} />
      {data.customerName && <ReceiptRow small={small} l="Khách" r={data.customerName} />}
      {rule}
      {data.lines.map((l, i) => (
        <div key={i} className="mb-1">
          <div className="font-bold">
            {i + 1}. {l.name}
          </div>
          <ReceiptRow small={small} l={`   ${l.qty} ${l.unit} x ${formatVND(l.unitPrice)}`} r={formatVND(l.unitPrice * l.qty)} strong />
          {l.discount > 0 && <ReceiptRow small={small} l="   Giảm giá" r={`-${formatVND(l.discount)}`} />}
        </div>
      ))}
      {(data.gifts?.length ?? 0) > 0 && (
        <div data-testid="receipt-gifts">
          {dash}
          <div className="text-center font-bold">-- QUÀ TẶNG --</div>
          {data.gifts!.map((g, i) => (
            <ReceiptRow key={i} small={small} l={`   ${g.qty} x ${g.name} (${g.unit})`} r="0đ" />
          ))}
        </div>
      )}
      {rule}
      <ReceiptRow small={small} l="Tạm tính" r={formatVND(data.subtotal)} />
      {data.discount > 0 && <ReceiptRow small={small} l="Giảm giá / voucher" r={`-${formatVND(data.discount)}`} />}
      <Bar size={small ? 16 : 20}>
        <div className="flex items-baseline justify-between gap-2">
          <span style={{ fontSize: small ? 12 : 13 }}>TỔNG CỘNG</span>
          <span className="tabular-nums">{formatVND(data.total)}đ</span>
        </div>
      </Bar>
      {data.cashReceived != null && <ReceiptRow small={small} l="Khách đưa (tiền mặt)" r={formatVND(data.cashReceived)} />}
      {data.cashReceived != null && <ReceiptRow small={small} l="Tiền thừa trả khách" r={formatVND(data.change)} strong />}
      {data.transfer > 0 && <ReceiptRow small={small} l="Chuyển khoản" r={formatVND(data.transfer)} />}
      {data.debt > 0 && <ReceiptRow small={small} l="Ghi nợ" r={formatVND(data.debt)} strong />}
      {data.debtBefore != null && data.debtAfter != null && (data.debtBefore > 0 || data.debt > 0) && (
        <ReceiptRow small={small} l="Nợ cũ / Nợ mới" r={`${formatVND(data.debtBefore)}/${formatVND(data.debtAfter)}`} />
      )}
      {rule}
      {data.payQr ? (
        <div className="text-center" data-testid="receipt-payqr">
          <Bar size={small ? 13 : 14}>
            <div className="text-center">QUÉT MÃ ĐỂ THANH TOÁN</div>
          </Bar>
          <div className="flex justify-center">
            <QrImage value={data.payQr.payload} size={small ? 120 : 168} label="QR thanh toán VietQR" />
          </div>
          <b>Số tiền: {formatVND(data.payQr.amount)}đ</b>
          <br />
          Nội dung CK: <b>{data.payQr.content}</b>
          {data.payQr.account && (
            <>
              <br />
              {data.payQr.account}
            </>
          )}
        </div>
      ) : (
        <>
          <div className="text-center font-bold">{SHOP_RECEIPT.footer}</div>
          <div className="flex justify-around text-center">
            <div>
              <QrImage value={SHOP_RECEIPT.websiteUrl} size={w.qrPx} label="QR website" />
              Website
            </div>
            <div>
              <QrImage value={SHOP_RECEIPT.zaloUrl} size={w.qrPx} label="QR Zalo" />
              Zalo shop
            </div>
          </div>
        </>
      )}
      {data.einvoice && (
        <div className="mt-1.5 text-center" data-testid="receipt-einvoice">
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
        <div className="mt-1.5 text-center" data-testid="receipt-wheel">
          {dash}
          <b>QUAY VÒNG QUAY MAY MẮN</b>
          <br />
          Quét QR trong 24 giờ để nhận quà
          <div className="flex justify-center">
            <QrImage value={data.wheelInvite.url} size={w.qrPx} label="QR vòng quay may mắn" />
          </div>
        </div>
      )}
      <div className="mt-1.5 text-center font-bold">{SHOP_RECEIPT.thanks}</div>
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

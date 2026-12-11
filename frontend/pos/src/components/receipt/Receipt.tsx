import { createPortal } from 'react-dom'
import { formatDateTime, formatVND } from '../../lib/format'
import { PAPER, SHOP_RECEIPT, type PaperSize } from './config'
import { QrImage } from './QrImage'
import type { ReceiptData } from './receiptData'

function ReceiptRow({ l, r, strong, small }: { l: string; r: string; strong?: boolean; small: boolean }) {
  return (
    <div className={`flex justify-between gap-2 ${strong ? 'font-semibold' : ''}`} style={strong ? { fontSize: small ? 13 : 14, lineHeight: '20px' } : undefined}>
      <span>{l}</span>
      <span className="tabular-nums">{r}</span>
    </div>
  )
}

/**
 * Hóa đơn K80/K58 theo wireframe mục 1 (mono, đường nét đứt, 2 QR cuối bill).
 * - `<Receipt>`: bản xem trên màn hình.
 * - `<PrintReceipt>`: gắn vào <body> và chỉ nó được in (CSS @page + ẩn phần còn lại của trang).
 */
export function Receipt({ data, paper = 'K80', className }: { data: ReceiptData; paper?: PaperSize; className?: string }) {
  const w = PAPER[paper]
  const small = paper === 'K58'
  const hr = <div className="my-2 border-t border-dashed border-black" />
  return (
    <section
      aria-label={`Hóa đơn ${paper}`}
      data-testid="receipt"
      className={`receipt bg-white text-black ${className ?? ''}`}
      style={{
        width: `${w.bodyMm}mm`,
        fontFamily: "'Roboto Mono', ui-monospace, Menlo, Consolas, monospace",
        fontSize: small ? 10.5 : 11.5,
        lineHeight: '16px',
        padding: '4mm 0',
      }}
    >
      <div className="text-center">
        <img src="/receipt-logo.png" alt="" width={small ? 90 : 120} height={small ? 90 : 120} style={{ display: 'block', margin: '0 auto 4px', imageRendering: 'pixelated' }} />
        <b style={{ fontSize: small ? 14 : 16, lineHeight: '22px' }}>{SHOP_RECEIPT.name}</b>
        <br />
        {SHOP_RECEIPT.tagline}
        <br />
        {SHOP_RECEIPT.address}
        <br />
        Hotline: {SHOP_RECEIPT.hotline}
      </div>
      {hr}
      <div>
        HĐ: {data.code}
        <br />
        Ngày: {formatDateTime(data.createdAt)}
        <br />
        TN: {data.cashier}
        {data.customerName ? ` · KH: ${data.customerName}` : ''}
      </div>
      {hr}
      {data.lines.map((l, i) => (
        <div key={i} className="mb-1">
          <div>
            {l.name} ({l.unit})
          </div>
          <ReceiptRow small={small} l={`  ${l.qty} x ${formatVND(l.unitPrice)}`} r={formatVND(l.unitPrice * l.qty)} />
          {l.discount > 0 && <ReceiptRow small={small} l="  Giảm" r={`-${formatVND(l.discount)}`} />}
        </div>
      ))}
      {(data.gifts?.length ?? 0) > 0 && (
        <div data-testid="receipt-gifts">
          {hr}
          <div className="font-semibold">QUÀ TẶNG</div>
          {data.gifts!.map((g, i) => (
            <ReceiptRow key={i} small={small} l={`  ${g.qty} x ${g.name} (${g.unit})`} r="0" />
          ))}
        </div>
      )}
      {hr}
      <ReceiptRow small={small} l="Tạm tính" r={formatVND(data.subtotal)} />
      {data.discount > 0 && <ReceiptRow small={small} l="Giảm giá" r={`-${formatVND(data.discount)}`} />}
      <ReceiptRow small={small} l="TỔNG" r={formatVND(data.total)} strong />
      {data.cashReceived != null && <ReceiptRow small={small} l="Tiền mặt" r={formatVND(data.cashReceived)} />}
      {data.cashReceived != null && <ReceiptRow small={small} l="Tiền thừa" r={formatVND(data.change)} />}
      {data.transfer > 0 && <ReceiptRow small={small} l="Chuyển khoản" r={formatVND(data.transfer)} />}
      {data.debt > 0 && <ReceiptRow small={small} l="Ghi nợ" r={formatVND(data.debt)} />}
      {data.debtBefore != null && data.debtAfter != null && (data.debtBefore > 0 || data.debt > 0) && (
        <ReceiptRow small={small} l="Nợ cũ / Nợ mới" r={`${formatVND(data.debtBefore)}/${formatVND(data.debtAfter)}`} />
      )}
      {hr}
      <div className="flex justify-around text-center">
        <div>
          <QrImage value={SHOP_RECEIPT.zaloUrl} size={w.qrPx} label="QR Zalo" />
          Zalo
        </div>
        <div>
          <QrImage value={SHOP_RECEIPT.messengerUrl} size={w.qrPx} label="QR Messenger" />
          Messenger
        </div>
      </div>
      {data.einvoice && (
        <div className="mt-1.5 text-center" data-testid="receipt-einvoice">
          {hr}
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
          {hr}
          <b>QUAY VÒNG QUAY MAY MẮN</b>
          <br />
          Quét QR trong 24 giờ để nhận quà
          <div className="flex justify-center">
            <QrImage value={data.wheelInvite.url} size={w.qrPx} label="QR vòng quay may mắn" />
          </div>
        </div>
      )}
      <div className="mt-1.5 text-center">
        {SHOP_RECEIPT.footer}
        <br />
        {SHOP_RECEIPT.thanks}
      </div>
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

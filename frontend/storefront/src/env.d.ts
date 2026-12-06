/// <reference path="../.astro/types.d.ts" />

interface ImportMetaEnv {
  readonly PUBLIC_API_URL?: string
  readonly PUBLIC_TURNSTILE_SITEKEY?: string
  readonly PUBLIC_ZALO_URL?: string
  readonly PUBLIC_MESSENGER_URL?: string
  readonly PUBLIC_FLAGS?: string
  readonly PUBLIC_SHOP_ADDRESS?: string
  readonly PUBLIC_SHOP_HOTLINE?: string
  readonly PUBLIC_SHOP_MAPS_URL?: string
  readonly PUBLIC_ZALO_GROUP_URL?: string
}
interface ImportMeta {
  readonly env: ImportMetaEnv
}

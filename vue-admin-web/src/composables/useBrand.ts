import { computed, ref, watchEffect } from 'vue'
import { appConfig } from '@/config/app'
import { useUiStore } from '@/stores/modules/ui'
import { brandAssetUrl, checkStockBrand } from '@/utils/brand'

const stockLogo = ref(false)
const stockFavicon = ref(false)

export function useBrand() {
  const ui = useUiStore()
  const logoUrl = computed(() => brandAssetUrl('logo', appConfig.logo, ui.palette, stockLogo.value))
  const faviconUrl = computed(() =>
    brandAssetUrl('favicon', appConfig.favicon, ui.palette, stockFavicon.value),
  )
  return { logoUrl, faviconUrl }
}

export function initializeBrand() {
  const { faviconUrl } = useBrand()
  watchEffect(() => {
    let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    if (!link) {
      link = document.createElement('link')
      link.rel = 'icon'
      document.head.appendChild(link)
    }
    link.setAttribute('href', faviconUrl.value)
  })
  void checkStockBrand('logo', appConfig.logo).then((result) => (stockLogo.value = result))
  void checkStockBrand('favicon', appConfig.favicon).then((result) => (stockFavicon.value = result))
}

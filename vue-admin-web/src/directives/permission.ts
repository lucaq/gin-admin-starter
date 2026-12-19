import type { Directive } from 'vue'
import { useAuthStore } from '@/stores/modules/auth'
import { hasPermission } from '@/utils/permission'

export const permission: Directive<HTMLElement, string | string[]> = {
  mounted(element, binding) {
    const authStore = useAuthStore()
    if (!hasPermission(binding.value, authStore.permissions)) element.remove()
  },
  updated(element, binding) {
    const authStore = useAuthStore()
    if (!hasPermission(binding.value, authStore.permissions)) element.remove()
  },
}

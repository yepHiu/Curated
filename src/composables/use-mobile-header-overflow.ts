import {
  computed,
  inject,
  onBeforeUnmount,
  provide,
  ref,
  shallowReactive,
  type Component,
  type ComputedRef,
  type InjectionKey,
  type Ref,
} from "vue"
import { useMediaQuery } from "@vueuse/core"

/** Matches Tailwind `< md` and short landscape phones. Portrait tablets retain the full toolbar. */
export const MOBILE_HEADER_MEDIA_QUERY = "(max-width: 767px), (max-width: 1023px) and (max-height: 512px) and (pointer: coarse)"

export interface MobileHeaderOverflowAction {
  id: string
  label: string
  icon?: Component
  active?: boolean
  disabled?: boolean
  badge?: string | number
  onSelect: () => void
}

export interface MobileHeaderOverflowContext {
  isMobileHeader: Ref<boolean>
  items: ComputedRef<MobileHeaderOverflowAction[]>
  register: (key: string, getter: () => MobileHeaderOverflowAction[]) => () => void
}

const mobileHeaderOverflowKey: InjectionKey<MobileHeaderOverflowContext> = Symbol("mobile-header-overflow")

const fallbackIsMobile = ref(false)
const fallbackItems = computed<MobileHeaderOverflowAction[]>(() => [])
const fallbackContext: MobileHeaderOverflowContext = {
  isMobileHeader: fallbackIsMobile,
  items: fallbackItems,
  register: () => () => {},
}

export function provideMobileHeaderOverflow(): MobileHeaderOverflowContext {
  const isMobileHeader = useMediaQuery(MOBILE_HEADER_MEDIA_QUERY)
  const sources = shallowReactive<Map<string, () => MobileHeaderOverflowAction[]>>(new Map())

  const items = computed<MobileHeaderOverflowAction[]>(() => {
    const result: MobileHeaderOverflowAction[] = []
    for (const getter of sources.values()) {
      result.push(...getter())
    }
    return result
  })

  function register(key: string, getter: () => MobileHeaderOverflowAction[]) {
    sources.set(key, getter)
    return () => {
      if (sources.get(key) === getter) {
        sources.delete(key)
      }
    }
  }

  const context: MobileHeaderOverflowContext = {
    isMobileHeader,
    items,
    register,
  }
  provide(mobileHeaderOverflowKey, context)
  return context
}

export function useMobileHeaderOverflow(): MobileHeaderOverflowContext {
  return inject(mobileHeaderOverflowKey, fallbackContext)
}

export function useMobileHeaderOverflowItems(
  key: string,
  getter: () => MobileHeaderOverflowAction[],
): void {
  const ctx = useMobileHeaderOverflow()
  const unregister = ctx.register(key, getter)
  onBeforeUnmount(unregister)
}

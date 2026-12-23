<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue"
import { useI18n } from "vue-i18n"
import type { Movie } from "@/domain/movie/types"
import MediaStill from "@/components/jav-library/MediaStill.vue"
import { isInEdgeBackZone, resolveSwipeDirection } from "@/lib/touch-gestures"

const props = withDefaults(
  defineProps<{
    movies: Movie[]
    autoplayMs?: number
    autoplayTransitionMs?: number
    manualTransitionMs?: number
  }>(),
  {
    autoplayMs: 6000,
    autoplayTransitionMs: 760,
    manualTransitionMs: 420,
  },
)

const emit = defineEmits<{
  openDetails: [movieId: string]
  openPlayer: [movieId: string]
}>()

const { t } = useI18n()

const activeIndex = ref(0)
const activeTrackIndex = ref(0)
const trackTransitionEnabled = ref(true)
const trackTransitionMs = ref(props.autoplayTransitionMs)
const autoplayCycle = ref(0)
const dragOffsetPx = ref(0)
let touchStartX = 0
let touchStartY = 0
let touchStartTime = 0
let isSwiping = false
let didSwipe = false
let swipeLockedAxis: "x" | "y" | null = null
let timer: ReturnType<typeof setInterval> | undefined
let snapTimer: ReturnType<typeof setTimeout> | undefined

const safeMovies = computed(() => props.movies.filter((movie) => movie))
const total = computed(() => safeMovies.value.length)
const displaySlides = computed(() => {
  const movies = safeMovies.value
  if (movies.length <= 0) return []
  if (movies.length === 1) {
    return [
      {
        key: "hero-0",
        movie: movies[0],
        movieIndex: 0,
        clone: null as "head" | "tail" | null,
      },
    ]
  }

  return [
    ...[movies.length - 2, movies.length - 1].map((index) => ({
      key: `hero-head-${index}`,
      movie: movies[index]!,
      movieIndex: index,
      clone: "head" as const,
    })),
    ...movies.map((movie, index) => ({
      key: `hero-${index}`,
      movie,
      movieIndex: index,
      clone: null as "head" | "tail" | null,
    })),
    ...[0, 1].map((index) => ({
      key: `hero-tail-${index}`,
      movie: movies[index]!,
      movieIndex: index,
      clone: "tail" as const,
    })),
  ]
})

function normalizeIndex(index: number): number {
  if (total.value <= 0) return 0
  return (index + total.value) % total.value
}

const activeMovie = computed(() => safeMovies.value[activeIndex.value])
const trackStyle = computed(() => ({
  transform: `translateX(calc((100% - var(--hero-card-width)) / 2 - ${activeTrackIndex.value} * (var(--hero-card-width) + var(--hero-card-gap)) + ${dragOffsetPx.value}px))`,
  transitionDuration: `${trackTransitionMs.value}ms`,
}))

function stopSnapReset() {
  if (!snapTimer) return
  clearTimeout(snapTimer)
  snapTimer = undefined
}

function stopAutoplay() {
  if (!timer) return
  clearInterval(timer)
  timer = undefined
}

function startAutoplay() {
  stopAutoplay()
  if (total.value <= 1) return
  // Recreate the fill even when the current indicator is selected again.
  autoplayCycle.value++
  timer = setInterval(() => {
    setActiveMovieIndex(normalizeIndex(activeIndex.value + 1), false, "autoplay")
  }, props.autoplayMs)
}

function selectIndex(index: number) {
  if (index < 0 || index >= total.value) return
  setActiveMovieIndex(index, true, "manual")
}

function syncTrackIndexWithActive() {
  activeTrackIndex.value = total.value > 1 ? activeIndex.value + 2 : activeIndex.value
}

function queueTrackSnap(trackIndex: number) {
  stopSnapReset()
  snapTimer = setTimeout(() => {
    trackTransitionEnabled.value = false
    activeTrackIndex.value = trackIndex
    setTimeout(() => {
      trackTransitionEnabled.value = true
    }, 16)
  }, trackTransitionMs.value + 40)
}

function setActiveMovieIndex(
  index: number,
  restartAutoplay: boolean,
  trigger: "manual" | "autoplay",
) {
  if (index < 0 || index >= total.value) return

  const currentIndex = activeIndex.value
  activeIndex.value = index
  trackTransitionMs.value =
    trigger === "manual" ? props.manualTransitionMs : props.autoplayTransitionMs

  if (total.value <= 1) {
    activeTrackIndex.value = index
  } else {
    let targetTrackIndex = index + 2
    let snapTrackIndex: number | undefined

    if (currentIndex === total.value - 1 && index === 0) {
      targetTrackIndex = total.value + 2
      snapTrackIndex = 2
    } else if (currentIndex === 0 && index === total.value - 1) {
      targetTrackIndex = 1
      snapTrackIndex = total.value + 1
    }

    trackTransitionEnabled.value = true
    activeTrackIndex.value = targetTrackIndex

    if (snapTrackIndex !== undefined) {
      queueTrackSnap(snapTrackIndex)
    } else {
      stopSnapReset()
    }
  }

  if (restartAutoplay) {
    startAutoplay()
  }
}

function getSlideState(movieIndex: number): "active" | "prev" | "next" | "hidden" {
  if (total.value <= 0) return "hidden"
  if (movieIndex === activeIndex.value) return "active"
  if (total.value > 1 && movieIndex === normalizeIndex(activeIndex.value - 1)) return "prev"
  if (total.value > 1 && movieIndex === normalizeIndex(activeIndex.value + 1)) return "next"
  return "hidden"
}

function getSlideCardClass(movieIndex: number): string {
  const state = getSlideState(movieIndex)
  if (state === "active") {
    return "scale-100 opacity-100 ring-1 ring-white/12 shadow-2xl shadow-foreground/10 dark:shadow-black/35"
  }
  if (state === "prev" || state === "next") {
    return "scale-[0.91] opacity-82 brightness-75 saturate-[0.82] shadow-xl shadow-foreground/8 dark:shadow-black/24"
  }
  return "scale-[0.86] opacity-44 brightness-[0.62] saturate-[0.72]"
}

function getSlideImageClass(movieIndex: number): string {
  return getSlideState(movieIndex) === "active" ? "scale-100" : "scale-105"
}

function onSlideClick(index: number) {
  if (didSwipe) {
    didSwipe = false
    return
  }
  if (index === activeIndex.value) return
  selectIndex(index)
}

function onHeroTouchStart(e: TouchEvent) {
  if (total.value <= 1 || e.touches.length !== 1) return
  const touch = e.touches[0]!
  if (isInEdgeBackZone(touch.clientX)) {
    isSwiping = false
    return
  }
  touchStartX = touch.clientX
  touchStartY = touch.clientY
  touchStartTime = Date.now()
  isSwiping = true
  didSwipe = false
  swipeLockedAxis = null
  stopAutoplay()
}

function onHeroTouchMove(e: TouchEvent) {
  if (!isSwiping || e.touches.length !== 1) return
  const touch = e.touches[0]!
  const dx = touch.clientX - touchStartX
  const dy = touch.clientY - touchStartY
  if (!swipeLockedAxis) {
    if (Math.hypot(dx, dy) < 10) return
    if (Math.abs(dy) > Math.abs(dx)) {
      swipeLockedAxis = "y"
      isSwiping = false
      startAutoplay()
      return
    }
    swipeLockedAxis = "x"
  }
  if (swipeLockedAxis === "x") {
    e.preventDefault()
    trackTransitionEnabled.value = false
    dragOffsetPx.value = dx
    if (Math.abs(dx) > 8) didSwipe = true
  }
}

function onHeroTouchEnd(e: TouchEvent) {
  if (!isSwiping && swipeLockedAxis !== "x") return
  const wasHorizontal = swipeLockedAxis === "x"
  const touch = e.changedTouches[0]
  const endX = touch ? touch.clientX : touchStartX + dragOffsetPx.value
  const endY = touch ? touch.clientY : touchStartY
  const elapsedMs = touchStartTime ? Date.now() - touchStartTime : 0
  isSwiping = false
  swipeLockedAxis = null
  dragOffsetPx.value = 0
  trackTransitionEnabled.value = true

  if (!wasHorizontal) {
    startAutoplay()
    return
  }
  const dir = resolveSwipeDirection({
    startX: touchStartX,
    startY: touchStartY,
    endX,
    endY,
    elapsedMs,
  })
  if (dir === "left") {
    selectIndex(normalizeIndex(activeIndex.value + 1))
  } else if (dir === "right") {
    selectIndex(normalizeIndex(activeIndex.value - 1))
  } else {
    startAutoplay()
  }
}

function onHeroTouchCancel() {
  isSwiping = false
  swipeLockedAxis = null
  dragOffsetPx.value = 0
  trackTransitionEnabled.value = true
  startAutoplay()
}

watch(total, (nextTotal) => {
  if (nextTotal === 0) {
    activeIndex.value = 0
    activeTrackIndex.value = 0
    trackTransitionMs.value = props.autoplayTransitionMs
    stopAutoplay()
    stopSnapReset()
    return
  }
  if (activeIndex.value >= nextTotal) {
    activeIndex.value = 0
  }
  syncTrackIndexWithActive()
  startAutoplay()
}, { immediate: true })

watch(() => props.autoplayMs, startAutoplay)

onBeforeUnmount(() => {
  stopAutoplay()
  stopSnapReset()
})
</script>

<template>
  <section
    data-home-hero
    class="relative isolate"
  >
    <div
      data-home-hero-shell
      class="flex w-full justify-center px-0 py-4 lg:py-5"
    >
      <div
        class="w-full"
      >
        <div
          data-home-hero-frame
          class="w-full overflow-visible"
        >
          <div
            data-home-hero-stage
            class="relative w-full overflow-hidden touch-pan-y [--hero-card-fraction:0.82] [--hero-card-gap:0.75rem] [--hero-card-width:calc(var(--hero-card-fraction)*100%)] sm:[--hero-card-fraction:0.76] sm:[--hero-card-gap:0.9rem] lg:[--hero-card-fraction:0.68] lg:[--hero-card-gap:1rem] xl:[--hero-card-fraction:0.64]"
            :class="activeMovie ? 'aspect-[calc(1.5/var(--hero-card-fraction))]' : 'h-[clamp(22rem,44vw,40rem)] sm:h-[clamp(25rem,46vw,44rem)]'"
            @touchstart.passive="onHeroTouchStart"
            @touchmove="onHeroTouchMove"
            @touchend="onHeroTouchEnd"
            @touchcancel="onHeroTouchCancel"
          >
            <template v-if="activeMovie">
              <div
                class="absolute inset-0 overflow-hidden"
              >
                <div
                  data-home-hero-track
                  class="flex h-full gap-[var(--hero-card-gap)] will-change-transform"
                  :class="
                    trackTransitionEnabled
                      ? 'transition-transform duration-700 ease-[cubic-bezier(0.22,1,0.36,1)]'
                      : 'transition-none'
                  "
                  :style="trackStyle"
                >
                  <article
                    v-for="slide in displaySlides"
                    :key="slide.key"
                    data-home-hero-slide
                    :data-hero-slide-state="getSlideState(slide.movieIndex)"
                    :data-hero-slide-clone="slide.clone ?? undefined"
                    class="group relative h-full w-[var(--hero-card-width)] shrink-0 overflow-hidden rounded-[1.35rem] border border-black/8 bg-background/8 transition-[transform,opacity,box-shadow,filter] duration-700 ease-[cubic-bezier(0.22,1,0.36,1)] dark:border-white/10 dark:bg-black/25 sm:rounded-[1.6rem]"
                    :class="getSlideCardClass(slide.movieIndex)"
                    @click="onSlideClick(slide.movieIndex)"
                  >
                    <MediaStill
                      v-if="slide.movie.coverUrl || slide.movie.thumbUrl"
                      :src="slide.movie.coverUrl || slide.movie.thumbUrl || ''"
                      :alt="slide.movie.code"
                      class="absolute inset-0 h-full w-full object-cover object-center transition-transform duration-700 ease-[cubic-bezier(0.22,1,0.36,1)]"
                      :class="getSlideImageClass(slide.movieIndex)"
                      loading="eager"
                      fetch-priority="high"
                    />
                    <div
                      v-else
                      class="absolute inset-0 bg-gradient-to-br from-primary/30 via-accent/20 to-card"
                      aria-hidden="true"
                    />
                    <div
                      data-hero-slide-overlay
                      class="absolute inset-0 bg-[linear-gradient(180deg,rgba(8,10,14,0.04)_0%,rgba(8,10,14,0.22)_58%,rgba(8,10,14,0.72)_100%)]"
                      aria-hidden="true"
                    />
                    <div class="absolute inset-x-0 bottom-0 flex items-end justify-between gap-4 p-4 sm:p-5 lg:p-6">
                      <div class="min-w-0 space-y-0 text-white">
                        <p
                          data-hero-slide-code
                          class="w-fit max-w-full truncate border-b-2 border-white/70 text-lg font-semibold tracking-normal text-white uppercase sm:text-xl lg:text-2xl"
                        >
                          {{ slide.movie.code }}
                        </p>
                        <h2
                          data-hero-slide-title
                          class="truncate text-base font-semibold sm:text-lg lg:text-[1.35rem]"
                        >
                          {{ slide.movie.title }}
                        </h2>
                      </div>

                      <div
                        v-if="slide.movieIndex === activeIndex"
                        class="hidden shrink-0 items-center gap-2 sm:flex"
                      >
                        <button
                          type="button"
                          class="glass-media rounded-full px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-black/70"
                          @click.stop="emit('openDetails', slide.movie.id)"
                        >
                          {{ t("home.heroDetailsAction") }}
                        </button>
                        <button
                          type="button"
                          class="glass-control rounded-full bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90"
                          @click.stop="emit('openPlayer', slide.movie.id)"
                        >
                          {{ t("home.heroPlayAction") }}
                        </button>
                      </div>
                    </div>
                  </article>
                </div>
              </div>
            </template>

            <div
              v-else
              class="relative flex h-full items-end px-5 py-5 sm:px-6 sm:py-6 lg:px-8 lg:py-7 xl:px-10"
            >
              <div class="max-w-xl space-y-3">
                <p class="text-[0.68rem] font-medium tracking-[0.32em] text-muted-foreground uppercase">
                  {{ t("home.heroEyebrow") }}
                </p>
                <h1 class="text-3xl leading-none font-semibold sm:text-4xl lg:text-6xl">
                  {{ t("home.emptyTitle") }}
                </h1>
                <p class="text-sm leading-6 text-muted-foreground sm:text-base">
                  {{ t("home.emptyBody") }}
                </p>
              </div>
            </div>
          </div>
        </div>

        <div
          data-home-hero-progress-rail
          class="relative mx-auto mt-3 w-3/4 max-w-[28rem] rounded-[1.4rem] glass-control px-5 py-4"
        >
          <div class="grid grid-cols-8 gap-2">
            <button
              v-for="(_, index) in safeMovies"
              :key="index"
              type="button"
              data-hero-progress-item
              :data-hero-progress-item-active="index === activeIndex ? 'true' : undefined"
              class="h-1.5 overflow-hidden rounded-full transition-colors duration-200"
              :class="
                index === activeIndex
                  ? 'bg-primary/35'
                  : 'bg-foreground/12 hover:bg-foreground/24'
              "
              :aria-current="index === activeIndex ? 'true' : undefined"
              :aria-label="`${t('home.heroProgressLabel')} ${index + 1}`"
              @click="selectIndex(index)"
            >
              <span
                v-if="index === activeIndex"
                :key="autoplayCycle"
                data-hero-progress-fill
                aria-hidden="true"
                class="block h-full rounded-full bg-primary"
                :class="{ 'hero-countdown': total > 1 }"
                :style="{ animationDuration: `${autoplayMs}ms` }"
              />
            </button>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.hero-countdown {
  animation: hero-fill linear both;
}

@keyframes hero-fill {
  from { transform: translateX(-100%); }
  to { transform: translateX(0); }
}

@media (prefers-reduced-motion: reduce) {
  .hero-countdown {
    animation-timing-function: steps(6);
  }
}
</style>

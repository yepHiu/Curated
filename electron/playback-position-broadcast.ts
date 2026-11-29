/** 时间位置广播间隔。状态变化不使用这个间隔。 */
export const nativePositionBroadcastMs = 150

/** 合并连续的播放时间广播，并在状态变化时立刻补发最后位置。 */
export class PositionBroadcastCoalescer {
  private timer?: ReturnType<typeof setTimeout>
  private pending = false

  constructor(
    private readonly emit: () => void,
    private readonly delayMs = nativePositionBroadcastMs,
  ) {}

  /** 时间推进只排队一次；其它变化清掉排队并立即广播。 */
  note(immediate: boolean): void {
    if (immediate) {
      this.cancel()
      this.emit()
      return
    }
    if (this.pending) return
    this.pending = true
    this.timer = setTimeout(() => {
      // 间隔到达后补发一次合并的时间位置。
      this.pending = false
      this.timer = undefined
      this.emit()
    }, this.delayMs)
  }

  /** 停止播放时取消尚未发出的时间广播。 */
  cancel(): void {
    if (this.timer) clearTimeout(this.timer)
    this.timer = undefined
    this.pending = false
  }
}

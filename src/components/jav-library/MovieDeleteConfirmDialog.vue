<script lang="ts">
/**
 * 单一实现导出：删除确认弹窗取消按钮的局部圆角变体。
 * 业务弹窗模板与控件画板共同引用此定义，避免复制样式 class。
 */
export const movieDeleteDialogCancelButtonProps = {
  type: "button" as const,
  variant: "outline" as const,
  size: "default" as const,
  class: "rounded-2xl",
}
</script>

<script setup lang="ts">
import { useI18n } from "vue-i18n"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

const props = defineProps<{
  variant: "trash" | "permanent"
}>()

const open = defineModel<boolean>("open", { required: true })

const emit = defineEmits<{
  confirm: []
}>()

const { t } = useI18n()

function onConfirm() {
  open.value = false
  emit("confirm")
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="rounded-3xl border-border/70 sm:max-w-md">
      <DialogHeader>
        <DialogTitle>
          {{
            props.variant === "trash"
              ? t("detailPanel.moveToTrash")
              : t("detailPanel.deleteMoviePermanently")
          }}
        </DialogTitle>
        <DialogDescription class="text-pretty">
          {{
            props.variant === "trash"
              ? t("detailPanel.moveToTrashConfirm")
              : t("detailPanel.deleteMoviePermanentlyConfirm")
          }}
        </DialogDescription>
      </DialogHeader>
      <DialogFooter class="gap-3">
        <DialogClose as-child>
          <Button v-bind="movieDeleteDialogCancelButtonProps">
            {{ t("common.cancel") }}
          </Button>
        </DialogClose>
        <Button
          type="button"
          variant="destructive"
          class="rounded-2xl"
          @click="onConfirm"
        >
          {{
            props.variant === "trash"
              ? t("detailPanel.confirmMoveToTrash")
              : t("detailPanel.confirmDeletePermanently")
          }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import type { LetterView } from "../api";
import { t } from "../i18n";

const props = defineProps<{ letter: LetterView | null }>();

const sheet = ref<HTMLElement | null>(null);
const translate = ref(100);
const transition = ref("none");
const hintVisible = ref(false);
const printable = ref(false);
const printedAt = ref("");

let startY = 0;
let startTranslate = 100;

const paragraphs = computed(() => {
  const content = props.letter?.content ?? "";

  return content
    .split(/\n+/)
    .map((line) => line.trim())
    .filter(Boolean);
});

const sleep = (ms: number) =>
  new Promise<void>((resolve) => {
    window.setTimeout(resolve, ms);
  });

// 弹出纸张头部，留出可抓取的一角；拖动逻辑只在 printable 之后生效。
// 重置会让这一轮 reveal 的续作失效，避免重置后又冒出一张可拖动的空信纸。
let revealGeneration = 0;

const reveal = async () => {
  const current = ++revealGeneration;
  printedAt.value = new Date().toLocaleString();
  transition.value = "transform 2s cubic-bezier(0.19, 1, 0.22, 1)";
  translate.value = 85;

  await sleep(1000);
  if (current !== revealGeneration) {
    return;
  }

  hintVisible.value = true;
  printable.value = true;
};

const reset = () => {
  revealGeneration += 1;
  printable.value = false;
  hintVisible.value = false;
  startY = 0;
  startTranslate = 100;
  transition.value = "none";
  translate.value = 100;
  printedAt.value = "";
};

const onPointerDown = (event: PointerEvent) => {
  if (!printable.value || !sheet.value) {
    return;
  }

  sheet.value.setPointerCapture(event.pointerId);
  startY = event.clientY;
  startTranslate = translate.value;
  transition.value = "none";
  hintVisible.value = false;
};

const onPointerMove = (event: PointerEvent) => {
  if (!startY || !sheet.value) {
    return;
  }

  const deltaY = event.clientY - startY;
  const paperHeight = sheet.value.offsetHeight;
  if (paperHeight === 0) {
    return;
  }

  let next = startTranslate + (deltaY / paperHeight) * 100;
  if (next > 85) {
    next = 85;
  }
  if (next < 0) {
    next = 0;
  }

  translate.value = next;
};

const onPointerUp = (event: PointerEvent) => {
  startY = 0;

  if (sheet.value) {
    try {
      sheet.value.releasePointerCapture(event.pointerId);
    } catch {
      // 指针捕获已经释放时忽略即可。
    }
  }
};

defineExpose({ reveal, reset });
</script>

<template>
  <div class="paper-slot-area">
    <div
      ref="sheet"
      class="paper"
      :style="{
        transform: 'translateY(' + translate + '%)',
        transition: transition,
      }"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
    >
      <div v-show="hintVisible" class="pull-hint">
        {{ t("paper.pull-hint") }}
      </div>
      <div class="paper-header">
        <img
          v-if="letter?.avatar"
          class="avatar"
          :src="letter.avatar"
          :alt="t('paper.avatar-alt')"
        />
        <div v-else class="avatar" />
        <h2>{{ letter?.title || t("paper.title-fallback") }}</h2>
        <div class="date">{{ printedAt }}</div>
      </div>
      <div class="paper-content">
        <p v-for="(paragraph, index) in paragraphs" :key="index">
          {{ paragraph }}
        </p>
        <p v-if="letter" class="letter-signature">
          {{ t("paper.signature-prefix") + letter.sign }}
        </p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.paper-slot-area {
  position: absolute;
  bottom: 160px;
  width: 85%;
  max-width: 400px;
  height: calc(100vh - 160px);
  overflow: hidden;
  z-index: 5;
  pointer-events: none;
  filter: drop-shadow(0 18px 26px rgba(74, 58, 42, 0.12));
}

.paper {
  position: absolute;
  bottom: 0;
  left: 0;
  width: 100%;
  min-height: 150vh;
  background: linear-gradient(
    180deg,
    #fffdf8 0%,
    var(--paper-color) 26%,
    #fbf3e5 100%
  );
  border: 1px solid #dccfbf;
  border-radius: 18px 18px 10px 10px;
  border-bottom: none;
  box-shadow:
    0 -8px 18px rgba(77, 59, 41, 0.1),
    inset 0 1px 0 rgba(255, 255, 255, 0.8),
    inset 0 -1px 0 rgba(120, 93, 60, 0.08);
  padding: 40px 25px 100px;
  transform: translateY(100%);
  pointer-events: auto;
  touch-action: none;
  will-change: transform;
}

.paper::after {
  content: "";
  position: absolute;
  left: 0;
  top: 0;
  right: 0;
  height: 18px;
  border-radius: 18px 18px 0 0;
  background: linear-gradient(
    180deg,
    rgba(255, 255, 255, 0.7),
    rgba(255, 255, 255, 0)
  );
  pointer-events: none;
}

.paper::before {
  /* 侧边撕纸齿孔感 */
  content: "";
  position: absolute;
  left: 5px;
  top: 0;
  bottom: 0;
  width: 2px;
  border-left: 4px dotted rgba(120, 93, 60, 0.08);
}

.paper-header {
  text-align: center;
  border-bottom: 2px solid rgba(125, 21, 15, 0.55);
  padding-bottom: 25px;
  margin-bottom: 30px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.5), transparent);
}

.avatar {
  width: 60px;
  height: 60px;
  border-radius: 12px;
  background: linear-gradient(145deg, #ffffff, #e6ddcf);
  margin-bottom: 10px;
  box-shadow:
    0 8px 14px rgba(87, 67, 47, 0.15),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
  border: 1px solid rgba(125, 21, 15, 0.12);
  object-fit: cover;
  display: inline-block;
}

.paper h2 {
  color: var(--accent-red);
  font-size: 18px;
  letter-spacing: 1px;
  margin-bottom: 5px;
  text-shadow: 0 1px 0 rgba(255, 255, 255, 0.65);
}

.paper .date {
  font-family: monospace;
  font-size: 12px;
  color: #999;
}

.paper-content p {
  color: #333;
  font-size: 16px;
  line-height: 1.8;
  margin-bottom: 20px;
  text-align: justify;
  text-indent: 2em;
}

.paper-content .letter-signature {
  display: block;
  width: 100%;
  text-align: right;
  font-weight: bold;
  color: var(--accent-red);
  margin-top: 50px;
  white-space: pre-wrap;
  text-indent: 0;
}

.pull-hint {
  position: absolute;
  top: 10px;
  left: 50%;
  transform: translateX(-50%);
  color: var(--accent-red);
  font-size: 12px;
  font-weight: bold;
  opacity: 0;
  animation: bounce 2s infinite;
  padding: 4px 10px;
  border-radius: 999px;
  background: rgba(255, 249, 240, 0.78);
  border: 1px solid rgba(125, 21, 15, 0.12);
  box-shadow: 0 2px 8px rgba(87, 67, 47, 0.08);
}

@keyframes bounce {
  0%,
  100% {
    opacity: 0.3;
  }
  50% {
    opacity: 1;
    transform: translate(-50%, -5px);
  }
}
</style>

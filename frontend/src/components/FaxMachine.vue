<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { t } from "../i18n";
import type { MachineMode } from "../machine";

const props = defineProps<{ mode: MachineMode; message: string }>();

const emit = defineEmits<{ submit: [passCode: string]; reset: [] }>();

const input = ref("");
const locked = computed(() => props.mode !== "idle");

const lightClass = computed(() => {
  switch (props.mode) {
    case "capturing":
      return "loading";
    case "ready":
      return "ready";
    case "error":
      return "error";
    default:
      return "";
  }
});

const spectrumGlyphs = ["▇", "▃", "▅"];

let framesTimer: number | undefined;

function stopFrames() {
  if (framesTimer !== undefined) {
    window.clearInterval(framesTimer);
    framesTimer = undefined;
  }
}

function signalFrames(): string[] {
  const prefix = t("machine.lcd.signal");

  return [
    prefix + " ▇ ▃ ▃",
    prefix + " ▅ ▇ ▃",
    prefix + " ▃ ▅ ▇",
    prefix + " ▃ ▃ ▅",
  ];
}

function spectrumFrame(): string {
  const frame: string[] = [];

  for (let index = 0; index < 5; index += 1) {
    frame.push(
      spectrumGlyphs[Math.floor(Math.random() * spectrumGlyphs.length)],
    );
  }

  return frame.join(" ");
}

function startSignalFrames() {
  const frames = signalFrames();
  let index = 0;

  input.value = frames[0];
  framesTimer = window.setInterval(() => {
    index = (index + 1) % frames.length;
    input.value = frames[index];
  }, 220);
}

function startSpectrumFrames() {
  input.value = spectrumFrame();
  framesTimer = window.setInterval(() => {
    input.value = spectrumFrame();
  }, 180);
}

watch(
  () => props.mode,
  (mode) => {
    stopFrames();

    switch (mode) {
      case "capturing":
        startSignalFrames();
        break;
      case "ready":
        startSpectrumFrames();
        break;
      case "error":
        input.value = props.message;
        break;
      default:
        input.value = "";
    }
  },
  { immediate: true },
);

watch(
  () => props.message,
  (message) => {
    if (props.mode === "error") {
      input.value = message;
    }
  },
);

onBeforeUnmount(stopFrames);

function submit() {
  if (props.mode !== "idle") {
    return;
  }

  emit("submit", input.value.trim());
}

function reset() {
  if (props.mode === "capturing") {
    return;
  }

  emit("reset");
}
</script>

<template>
  <div class="machine-container">
    <div class="machine-body">
      <div class="machine-slit" />
      <div class="lcd-screen">
        <input
          v-model="input"
          class="lcd-input"
          type="text"
          :placeholder="t('machine.placeholder')"
          maxlength="64"
          autocomplete="off"
          autocapitalize="off"
          autocorrect="off"
          spellcheck="false"
          :disabled="locked"
        />
        <div class="power-light" :class="lightClass" />
      </div>
      <div class="machine-actions">
        <button id="submitBtn" :disabled="locked" @click="submit">
          {{ t("machine.submit") }}
        </button>
        <button
          id="resetBtn"
          type="button"
          :disabled="mode === 'capturing'"
          @click="reset"
        >
          {{ t("machine.reset") }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.machine-container {
  position: absolute;
  bottom: 0;
  width: 92%;
  max-width: 440px;
  height: 160px;
  z-index: 10;
  perspective: 1000px;
}

.machine-body {
  position: relative;
  width: 100%;
  height: 100%;
  background: linear-gradient(
    180deg,
    #f7f4ee 0%,
    var(--machine-body) 24%,
    var(--machine-body-deep) 100%
  );
  border-radius: 18px 18px 0 0;
  border: 1px solid #bcb4aa;
  border-bottom: none;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.8),
    inset 0 -16px 24px rgba(87, 67, 47, 0.14),
    0 -18px 34px rgba(61, 46, 31, 0.18);
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 20px;
}

/* 装饰：两侧散热槽 */
.machine-body::before,
.machine-body::after {
  content: "";
  position: absolute;
  top: 40px;
  width: 15px;
  height: 60px;
  background-image: linear-gradient(
    to bottom,
    rgba(125, 21, 15, 0.12) 2px,
    transparent 2px
  );
  background-size: 100% 6px;
}
.machine-body::before {
  left: 15px;
}
.machine-body::after {
  right: 15px;
}

/* 出纸口 */
.machine-slit {
  position: absolute;
  top: -2px;
  left: 50%;
  transform: translateX(-50%);
  width: 85%;
  height: 10px;
  background: linear-gradient(180deg, #1f1f1f, #3a332c);
  border-radius: 6px;
  border: 1px solid rgba(255, 255, 255, 0.18);
  box-shadow:
    inset 0 2px 4px rgba(0, 0, 0, 0.65),
    0 1px 0 rgba(255, 255, 255, 0.25);
}

/* LCD 屏幕 */
.lcd-screen {
  background: linear-gradient(
    180deg,
    #b8c19a,
    var(--lcd-bg) 45%,
    var(--lcd-bg-deep)
  );
  border: 3px solid #5d644a;
  border-top-color: #737c5d;
  width: 220px;
  height: 45px;
  display: flex;
  align-items: center;
  padding: 0 12px;
  border-radius: 10px;
  box-shadow:
    inset 0 3px 6px rgba(255, 255, 255, 0.18),
    inset 0 -4px 8px rgba(53, 61, 32, 0.32),
    0 4px 10px rgba(56, 45, 30, 0.12);
  margin-bottom: 15px;
  position: relative;
}

.lcd-screen::before {
  content: "";
  position: absolute;
  inset: 1px 1px auto 1px;
  height: 14px;
  border-radius: 8px 8px 12px 12px;
  background: linear-gradient(
    180deg,
    rgba(255, 255, 255, 0.35),
    rgba(255, 255, 255, 0)
  );
  pointer-events: none;
}

/* 状态指示灯 */
.power-light {
  position: absolute;
  right: -25px;
  top: 15px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #4a4a4a;
  box-shadow: inset 0 1px 1px rgba(255, 255, 255, 0.2);
}
.power-light.loading {
  background: #ffd84a;
  box-shadow: 0 0 5px #ffd84a;
}
.power-light.ready {
  background: #00ff00;
  box-shadow: 0 0 5px #00ff00;
}
.power-light.error {
  background: #ff3b30;
  box-shadow: 0 0 5px #ff3b30;
}

.lcd-input {
  background: transparent;
  border: none;
  outline: none;
  font-family: monospace;
  font-size: 18px;
  font-weight: bold;
  color: var(--lcd-text);
  width: 100%;
  text-align: center;
  text-shadow: 0 1px 0 rgba(255, 255, 255, 0.18);
}

.machine-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
}

/* 红色功能按钮 */
button {
  background: linear-gradient(
    180deg,
    var(--accent-red-light),
    var(--accent-red)
  );
  color: white;
  border: none;
  padding: 10px 30px;
  border-radius: 10px;
  font-weight: bold;
  box-shadow:
    0 5px 0 #5a0904,
    0 12px 20px rgba(93, 9, 4, 0.18),
    inset 0 1px 0 rgba(255, 255, 255, 0.25);
  cursor: pointer;
  transition:
    transform 0.1s,
    box-shadow 0.1s,
    filter 0.1s;
}
#submitBtn {
  min-width: 108px;
}

#resetBtn {
  min-width: 92px;
  background: linear-gradient(180deg, #d9d1c5, #b7aea1);
  color: #5d4b3d;
  box-shadow:
    0 5px 0 #8a7a69,
    0 12px 20px rgba(78, 64, 46, 0.12),
    inset 0 1px 0 rgba(255, 255, 255, 0.45);
}

#resetBtn:active {
  box-shadow:
    0 3px 0 #8a7a69,
    0 8px 14px rgba(78, 64, 46, 0.1),
    inset 0 1px 0 rgba(255, 255, 255, 0.35);
}

button:disabled {
  cursor: default;
  filter: saturate(0.4) brightness(0.95);
  box-shadow:
    0 4px 0 #7a5b59,
    0 10px 18px rgba(93, 9, 4, 0.1),
    inset 0 1px 0 rgba(255, 255, 255, 0.18);
}
button:active {
  transform: translateY(2px);
  box-shadow:
    0 3px 0 #5a0904,
    0 8px 14px rgba(93, 9, 4, 0.16),
    inset 0 1px 0 rgba(255, 255, 255, 0.2);
}
</style>

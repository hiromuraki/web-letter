<script setup lang="ts">
import { ref } from "vue";
import FaxMachine from "./components/FaxMachine.vue";
import PaperSheet from "./components/PaperSheet.vue";
import {
  ApiError,
  requestLetter,
  requestSession,
  type LetterView,
} from "./api";
import { t } from "./i18n";
import { useSpeaker } from "./composables/useSpeaker";
import type { MachineMode } from "./machine";

const mode = ref<MachineMode>("idle");
const message = ref("");
const letter = ref<LetterView | null>(null);
const paper = ref<InstanceType<typeof PaperSheet> | null>(null);
const audio = ref<HTMLAudioElement | null>(null);

// 每次解锁或重置都推进一代；异步步骤在 await 之后校验自己还属于当前代，
// 避免「重置之后，上一轮的网络响应、升纸动画与音乐又把它演一遍」。
let generation = 0;

const speaker = useSpeaker(audio);

const sleep = (ms: number) =>
  new Promise<void>((resolve) => {
    window.setTimeout(resolve, ms);
  });

function vibrate(pattern: number | number[]) {
  if (typeof navigator.vibrate !== "function") {
    return;
  }

  navigator.vibrate(pattern);
}

function abbreviate(detail: string): string {
  const text = detail.trim();
  const maxLength = 6;

  return text.length <= maxLength ? text : text.slice(0, maxLength) + "...";
}

function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case "AUTH_PASSCODE_INVALID":
        return t("machine.error.passcode");
      case "LETTER_UNAVAILABLE":
        return t("machine.error.no-letter");
      case "TOO_MANY_REQUESTS":
        return t("machine.error.busy");
      default:
        break;
    }

    return error.detail ? abbreviate(error.detail) : t("machine.error.network");
  }

  if (error instanceof DOMException && error.name === "AbortError") {
    return t("machine.error.timeout");
  }

  return t("machine.error.network");
}

async function unlock(passCode: string) {
  const current = ++generation;
  mode.value = "capturing";
  message.value = "";

  try {
    await sleep(1000);
    if (current !== generation) {
      return;
    }

    const token = await requestSession(passCode);
    if (current !== generation) {
      return;
    }

    const view = await requestLetter(token);
    if (current !== generation) {
      return;
    }

    await sleep(1000);
    if (current !== generation) {
      return;
    }

    letter.value = view;
    mode.value = "ready";
    vibrate([30, 50, 30]);

    await paper.value?.reveal();
    if (current !== generation) {
      return;
    }

    await sleep(1000);
    if (current !== generation) {
      return;
    }

    if (view.music) {
      void speaker.play(view.music).catch((error: unknown) => {
        console.error(error);
      });
    }
  } catch (error) {
    if (current !== generation) {
      return;
    }

    mode.value = "error";
    message.value = describeError(error);
    vibrate([40, 60, 40]);

    // 口令错、超时这类预期失败由界面呈现，不额外刷控制台。
    if (
      !(error instanceof ApiError) &&
      !(error instanceof DOMException && error.name === "AbortError")
    ) {
      console.error(error);
    }
  }
}

async function reset() {
  generation += 1;
  mode.value = "idle";
  message.value = "";
  letter.value = null;

  await speaker.stop();
  paper.value?.reset();
}

function submit(passCode: string) {
  void unlock(passCode);
}
</script>

<template>
  <PaperSheet ref="paper" :letter="letter" />
  <FaxMachine :mode="mode" :message="message" @submit="submit" @reset="reset" />
  <audio ref="audio" class="speaker" loop preload="none" />
</template>

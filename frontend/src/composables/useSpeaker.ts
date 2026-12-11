import { onBeforeUnmount, onMounted, type Ref } from "vue";

// 浏览器只允许在用户操作期间开始播放。解锁后的音乐不在手势里，Safari 会拒绝一次，
// 于是把它挂起到下一次 pointerdown / keydown，用户再碰一下页面就续上。
export function useSpeaker(audio: Ref<HTMLAudioElement | null>) {
  let pendingUrl = "";
  let currentUrl = "";

  const resumePending = async () => {
    const element = audio.value;
    if (!element || !pendingUrl) {
      return;
    }

    try {
      await element.play();
      pendingUrl = "";
    } catch {
      // 保持挂起，等下一次用户操作。
    }
  };

  const onActivation = () => {
    void resumePending();
  };

  onMounted(() => {
    const element = audio.value;
    if (element) {
      element.loop = true;
      element.preload = "none";
    }

    window.addEventListener("pointerdown", onActivation, { passive: true });
    window.addEventListener("keydown", onActivation);
    document.addEventListener("WeixinJSBridgeReady", onActivation);
  });

  onBeforeUnmount(() => {
    window.removeEventListener("pointerdown", onActivation);
    window.removeEventListener("keydown", onActivation);
    document.removeEventListener("WeixinJSBridgeReady", onActivation);
  });

  const stop = async () => {
    const element = audio.value;
    pendingUrl = "";
    currentUrl = "";

    if (!element) {
      return;
    }

    element.pause();
    element.removeAttribute("src");
    element.load();
    element.currentTime = 0;
  };

  const play = async (musicUrl: string) => {
    const element = audio.value;
    const nextUrl = musicUrl.trim();
    if (!element) {
      return;
    }
    if (!nextUrl) {
      await stop();

      return;
    }

    if (currentUrl !== nextUrl) {
      element.src = nextUrl;
      currentUrl = nextUrl;
    }

    pendingUrl = nextUrl;

    try {
      await element.play();
      pendingUrl = "";
    } catch (error) {
      if (!(
        error instanceof DOMException && error.name === "NotAllowedError"
      )) {
        throw error;
      }
    }
  };

  return { play, stop };
}

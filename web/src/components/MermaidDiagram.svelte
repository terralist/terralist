<script lang="ts">
  import { createEventDispatcher } from 'svelte';

  import context, { type Theme } from '@/context';
  import {
    buildMermaidFrame,
    type MermaidFrameEvent,
    type MermaidFrameRequest
  } from '@/lib/markdown/mermaidFrame';

  export let text: string;

  const dispatch = createEventDispatcher<{ failed: void }>();
  const theme = context.theme;
  const srcdoc = buildMermaidFrame();

  let frame: HTMLIFrameElement | null = null;
  let ready = false;
  let height = 0;

  const draw = (source: string, activeTheme: Theme): void => {
    const request: MermaidFrameRequest = { text: source, theme: activeTheme };
    // The sandboxed frame has an opaque origin, which only `*` can match.
    frame?.contentWindow?.postMessage(request, '*');
  };

  const handleMessage = (message: MessageEvent): void => {
    if (!frame || message.source !== frame.contentWindow) return;
    const event = message.data as MermaidFrameEvent | null;

    if (event?.type === 'ready') {
      ready = true;
    } else if (event?.type === 'rendered' && Number.isFinite(event.height)) {
      height = Math.ceil(event.height);
    } else if (event?.type === 'failed') {
      dispatch('failed');
    }
  };

  $: if (ready) draw(text, $theme);
</script>

<svelte:window on:message={handleMessage} />

<iframe
  class="md-mermaid"
  title="Mermaid diagram"
  sandbox="allow-scripts"
  {srcdoc}
  style:height="{height}px"
  style:color-scheme={$theme}
  bind:this={frame}></iframe>

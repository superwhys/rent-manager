<script setup lang="ts">
withDefaults(defineProps<{ name: string; size?: number }>(), { size: 20 })
const paths: Record<string, string> = {
  home: 'm3 10 9-7 9 7v10a1 1 0 0 1-1 1h-5v-7H9v7H4a1 1 0 0 1-1-1z',
  grid: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  building:
    'M5 21V4a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v17 M3 21h18 M9 7h1 M14 7h1 M9 11h1 M14 11h1 M9 15h1 M14 15h1 M10 21v-3h4v3',
  wallet:
    'M20 8V5a1 1 0 0 0-1-1H5a2 2 0 0 0 0 4h15v12H5a2 2 0 0 1-2-2V6 M20 12h-5v4h5',
  droplet: 'M12 3s7 8 7 12a7 7 0 0 1-14 0c0-4 7-12 7-12z M8 15a4 4 0 0 0 4 4',
  shield: 'm12 3 8 3v6c0 5-8 9-8 9s-8-4-8-9V6z m-4 9 3 3 5-5',
  lock: 'M8 10V7a4 4 0 0 1 8 0v3 M6 10h12v11H6z M12 14v3',
  settings:
    'M9 3h6l1 3 3 1 2 5-2 5-3 1-1 3H9l-1-3-3-1-2-5 2-5 3-1z M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0',
  users:
    'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2 M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M18 3a4 4 0 0 1 0 8 M22 21v-2a4 4 0 0 0-3-4',
  chart: 'M4 3v18h17 M8 16v-4 M13 16V8 M18 16V5',
  calendar: 'M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2M7 3v4m10-4v4M3 10h18M8 15h1m5 0h1',
  moon: 'M20.7 14A9 9 0 0 1 10 3.3a9 9 0 1 0 10.7 10.7Z',
  door: 'M3 21h18M6 21V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v17m-4-9v1',
  meter: 'M3.6 18a10 10 0 1 1 16.8 0H3.6ZM12 14l4-5M6 11l1 .5M12 6v1M18 11l-1 .5M10.5 14a1.5 1.5 0 1 0 3 0 1.5 1.5 0 1 0-3 0',
  receipt: 'M5 3h14v18l-3.5-2.3L12 21l-3.5-2.3L5 21ZM9 8h6m-6 5h4',
  more: 'M5 11a1 1 0 1 0 0 2 1 1 0 1 0 0-2m7 0a1 1 0 1 0 0 2 1 1 0 1 0 0-2m7 0a1 1 0 1 0 0 2 1 1 0 1 0 0-2',
  eye: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  hide: 'M3 3l18 18M6 6.8A17 17 0 0 0 2 12s3.5 7 10 7a10 10 0 0 0 5-1.3M9 5.5A10 10 0 0 1 12 5c6.5 0 10 7 10 7a17 17 0 0 1-3 4M10 10a3 3 0 0 0 4 4',
  mail: 'M3 7q0-2 2-2h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2ZM3 7l9 6 9-6',
  download: 'M12 3v12m-5-5 5 5 5-5M4 15v4q0 2 2 2h12q2 0 2-2v-4',
  clock: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3.5 2',
  pin: 'M12 22s8-8.2 8-13a8 8 0 0 0-16 0c0 4.8 8 13 8 13Zm3-13a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  'chevron-down': 'm6 9 6 6 6-6',
  'chevron-left': 'm15 5-7 7 7 7',
  'arrow-up': 'M5 17 18 4M6 4h12v12',
  person: 'M17 7a5 5 0 1 1-10 0 5 5 0 1 1 10 0ZM3 21a9 7 0 0 1 18 0H3Z',
  key: 'M20.5 10A6 6 0 1 0 9 11L2 18v4h4v-3h3v-3l3-3a6 6 0 0 0 8.5-3ZM16 7h.2',
  plus: 'M12 5v14 M5 12h14',
  search: 'M20 20l-5-5 M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0',
  'chevron-right': 'm9 5 7 7-7 7',
  'arrow-right': 'M4 12h16 m-6-6 6 6-6 6',
  check: 'm5 12 4 4L19 6',
  close: 'm6 6 12 12 M6 18 18 6',
  refresh:
    'M20 7a9 9 0 0 0-15-2L2 8 M2 3v5h5 M4 17a9 9 0 0 0 15 2l3-3 m0 5v-5h-5',
  edit: 'm15 4 5 5 M4 20l5-1L21 7a2 2 0 0 0-4-4L5 15z',
  trash: 'M3 6h18 M9 6V3h6v3 M5 6l1 15h12l1-15 M10 10v7 M14 10v7',
  logout: 'M9 3H4v18h5 M9 12h12 m-5-5 5 5-5 5',
  menu: 'M4 6h16 M4 12h16 M4 18h16',
  sun: 'M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M12 2v2 M12 20v2 M2 12h2 M20 12h2 M5 5l1 1 M18 18l1 1 M5 19l1-1 M18 6l1-1',
}
</script>

<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.6"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path :d="paths[name] || paths.grid" />
  </svg>
</template>

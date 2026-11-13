<script setup lang="ts">
defineProps<{ emoji: '🐑' | '🚢'; large?: boolean }>();
</script>
<template>
  <svg class="electric-logo" :class="{ large }" viewBox="0 0 84 72" role="img" :aria-label="emoji === '🐑' ? '🐑 Electric sheep' : '🚢 Electric ship'" fill="none" stroke-linecap="round" stroke-linejoin="round">
    <title>{{ emoji }}</title>
    <template v-if="emoji === '🐑'">
      <path class="outline-pink" d="M17 47C8 44 7 34 14 29C11 21 18 15 25 17C29 8 40 9 44 16C51 10 59 15 60 23C66 23 68 31 63 37L59 47C53 53 26 55 17 47Z" />
      <path class="outline-blue" d="M57 25L68 20L77 26L75 38L67 42L57 38M64 22L62 15L71 17M71 29h1M18 47L18 62L27 62L28 49M45 51L46 62L55 61L55 47" />
      <path class="outline-yellow" d="M14 35L8 38L7 32M28 26C24 20 18 25 22 30M36 18C30 19 31 25 35 26M45 29C49 22 55 29 50 33M34 37C26 34 24 43 31 44M40 43L44 37" />
      <path class="electric-spark" d="M6 14L11 9L9 18L15 14M63 57L68 51L65 62L73 58" />
    </template>
    <template v-else>
      <path class="outline-pink" d="M9 44L73 44L64 59L23 59Z" />
      <path class="outline-blue" d="M22 44L25 31H60L65 44M31 31V20H52V31M37 20V12H47V20M41 12V5M41 5L54 9L41 11" />
      <path class="outline-yellow" d="M30 37h5M42 37h5M54 37h4M36 25h4M45 25h4M7 65C13 61 18 68 24 65S34 61 41 65S52 68 58 65S68 61 76 65" />
      <path class="electric-spark" d="M10 23L15 18L12 29L19 25M65 15L71 9L68 20L77 15" />
    </template>
  </svg>
</template>

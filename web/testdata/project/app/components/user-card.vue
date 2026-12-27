<template lang="pug">
.card
  h1 {{ title }}
  button(@click="save(true)") Save
</template>

<script setup lang="ts">
import { ref } from 'vue'
const props = defineProps<{ title: string; a: number; b: number }>()
const used = ref(0)
// const x = compute(1, 2)
// if (x > 2) { doit() }
function save(force: boolean, a?: any) {
  if (force) {
    return 1
  } else {
    used.value++
  }
  for (const i of [1, 2]) { if (i) { while (used.value) { if (a) { if (props.a) { used.value-- } } } } }
  return 2
}
</script>

<style lang="stylus" scoped>
.card
  color red
</style>

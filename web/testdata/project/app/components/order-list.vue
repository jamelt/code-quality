<template lang="pug">
ul
  li(v-for="o in orders") {{ o }}
</template>

<script setup lang="ts">
import { computed, ref, onMounted, watch } from 'vue'
import { useCart } from './use-cart'
const emit = defineEmits<{ (e: 'save'): void; (e: 'closed'): void }>()
const orders = ref<string[]>([])
onMounted(() => { orders.value = [] })
const total = computed(() => orders.value.length)
const cart = useCart()
watch(total, (n) => { if (n) { cart.value = n } })
/** Load orders. */
function loadOrders(reset: boolean) {
  if (!reset) { return }
  emit('closed')
}
</script>

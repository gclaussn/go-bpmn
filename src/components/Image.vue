<script setup>
const {
  src,
  alt,
} = defineProps({
  src: String,
  alt: String,
})

</script>

<template>
  <div class="image-container">
    <img :src="`/go-bpmn/${src}`" :alt="alt" class="image" />
  </div>
</template>

<style>
  .image-container {
    margin-top: 2rem;
    display: flex;
    justify-content: center;
    align-items: center;
  }

  .image {
    width: 50%;
  }

  @media (min-width: 1024px) {
    .image {
      width: 35%;
    }
  }
</style>

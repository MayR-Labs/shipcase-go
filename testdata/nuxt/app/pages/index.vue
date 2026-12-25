<script setup lang="ts">
const { data } = await useFetch("/api/hello");
</script>

<template>
  <h1>Hello from {{ data?.setting }}</h1>
</template>

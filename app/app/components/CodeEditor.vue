<script setup lang="ts">
/**
 * A text area for Lua blocks.
 *
 * The Lab does not read this code, so it does not complete or check it; it
 * colours it, and makes it comfortable to type: monospace, tabs that indent
 * instead of leaving the field, and room to see what you are writing.
 */
defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()
</script>

<template>
  <div>
    <LuaInput
      :model-value="modelValue"
      :rows="16"
      placeholder="-- Lua, written into the file as it stands."
      label="Lua"
      tab-indents
      autofocus
      @update:model-value="emit('update:modelValue', $event)"
    />
    <p class="help">
      Written into the generated file exactly as it is here. Nothing in it is
      read or checked by the Lab.
    </p>
  </div>
</template>

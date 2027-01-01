<script setup lang="ts">
import { computed, watch } from "vue";
import {
  FlexRender,
  columnFilteringFeature,
  createFilteredRowModel,
  createSortedRowModel,
  filterFn_includesString,
  globalFilteringFeature,
  rowSortingFeature,
  sortFn_alphanumeric,
  sortFn_text,
  tableFeatures,
  useTable,
} from "@tanstack/vue-table";

const props = defineProps({
  columns: { type: Array, default: () => [] },
  data: { type: Array, default: () => [] },
  filter: { type: String, default: "" },
  empty: { type: String, default: "" },
});

const features = tableFeatures({
  columnFilteringFeature,
  globalFilteringFeature,
  rowSortingFeature,
  filteredRowModel: createFilteredRowModel(),
  sortedRowModel: createSortedRowModel(),
  filterFns: { includesString: filterFn_includesString },
  sortFns: { alphanumeric: sortFn_alphanumeric, text: sortFn_text },
});

const rows = computed(() => (Array.isArray(props.data) ? props.data : []) as any[]);
const cols = computed(() => (Array.isArray(props.columns) ? props.columns : []) as any[]);
const table = useTable({
  features,
  columns: cols as any,
  data: rows as any,
});

watch(
  () => props.filter,
  (value) => {
    table.setGlobalFilter(String(value || ""));
  },
  { immediate: true },
);

const emptyText = computed(() => props.empty || "");
const hasRows = computed(() => table.getRowModel().rows.length > 0);
</script>

<template>
  <div class="table-wrap">
    <table>
      <thead>
        <tr v-for="group in table.getHeaderGroups()" :key="group.id">
          <th
            v-for="header in group.headers"
            :key="header.id"
            @click="header.column.getToggleSortingHandler()?.($event)"
          >
            <FlexRender v-if="!header.isPlaceholder" :header="header" />
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-if="!hasRows">
          <td :colspan="Math.max(cols.length, 1)" class="empty">{{ emptyText }}</td>
        </tr>
        <tr v-for="row in table.getRowModel().rows" :key="row.id">
          <td v-for="cell in row.getAllCells()" :key="cell.id">
            <FlexRender :cell="cell" />
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped lang="scss">
.table-wrap {
  min-width: 0;
  overflow: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}
th,
td {
  padding: 6px 8px;
  text-align: left;
  white-space: nowrap;
  border-bottom: 1px solid var(--border);
}
th {
  color: var(--text-muted);
  font-weight: 600;
  cursor: pointer;
  user-select: none;
}
.empty {
  color: var(--text-muted);
  text-align: center;
  padding: 18px 8px;
}
</style>

<!-- SPDX-License-Identifier: Elastic-2.0 -->
<template>
  <TransactionDetail :id="String($route.params.id)" :key="$route.path" pending />
</template>

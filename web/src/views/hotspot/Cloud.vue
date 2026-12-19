<template>
  <PageLayout :title="t('settings.crumb')" :subtitle="t('nav.cloud')" icon="cloud">
    <SettingsCloud @open-login-page="router.push('/hotspot/settings')" />
  </PageLayout>
</template>

<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";
import PageLayout from "@/components/PageLayout.vue";
import SettingsCloud from "./settings/SettingsCloud.vue";

const { t } = useI18n();
const router = useRouter();
</script>

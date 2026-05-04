<template>
  <AppLayout>
    <div class="space-y-4">
      <section class="overflow-hidden rounded-[28px] border border-gray-200/80 bg-white/90 shadow-sm backdrop-blur dark:border-dark-700 dark:bg-[#0f1724]">
        <div class="flex flex-col gap-4 px-4 py-4 lg:px-5">
          <div class="flex flex-col gap-4 xl:flex-row xl:items-center xl:justify-between">
            <div class="flex min-w-0 items-start gap-3">
              <div class="flex h-12 w-12 flex-shrink-0 items-center justify-center rounded-2xl border border-primary-200 bg-primary-50 text-primary-600 shadow-sm dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-300">
                <svg class="h-6 w-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-9-8h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
                </svg>
              </div>
              <div class="min-w-0 space-y-2">
                <div class="flex flex-wrap items-center gap-2">
                  <h1 class="text-xl font-semibold tracking-tight text-gray-900 dark:text-white">
                    {{ t('imageStudio.title') }}
                  </h1>
                  <span class="inline-flex items-center gap-2 rounded-full border border-emerald-200 bg-emerald-50 px-3 py-1 text-xs font-medium text-emerald-700 dark:border-emerald-500/20 dark:bg-emerald-500/10 dark:text-emerald-300">
                    <span class="h-2 w-2 rounded-full bg-emerald-500"></span>
                    {{ previewMode ? t('imageStudio.previewMode') : t('imageStudio.liveMode') }}
                  </span>
                </div>
                <div class="flex flex-wrap items-center gap-2 text-xs">
                  <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                    {{ t('imageStudio.endpointLabel') }}: <span class="font-mono">{{ endpointBadgeText }}</span>
                  </span>
                  <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                    {{ t('imageStudio.historyLabel') }}: {{ historyItems.length }} {{ t('imageStudio.historyUnit') }}
                  </span>
                  <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                    {{ t('imageStudio.imageCountLabel') }}: {{ generatedImages.length || '--' }}
                  </span>
                </div>
              </div>
            </div>

          </div>
        </div>
      </section>

      <div class="grid gap-4 xl:grid-cols-[340px,minmax(0,1fr)]">
        <aside class="space-y-4 xl:sticky xl:top-24 self-start">
          <section class="overflow-hidden rounded-[28px] border border-gray-200 bg-white shadow-sm dark:border-dark-700 dark:bg-[#111827]">
            <div class="border-b border-gray-200 px-4 py-3 dark:border-dark-700">
              <div class="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  class="inline-flex items-center justify-center gap-2 rounded-2xl border px-3 py-2 text-sm font-medium transition"
                  :class="studioMode === 'text' ? activeTabClass : inactiveTabClass"
                  @click="studioMode = 'text'"
                >
                  <svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M4 6.75A2.25 2.25 0 016.25 4.5h11.5A2.25 2.25 0 0120 6.75v10.5A2.25 2.25 0 0117.75 19.5H6.25A2.25 2.25 0 014 17.25V6.75z" />
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M8 9.75h8M8 13.5h5" />
                  </svg>
                  {{ t('imageStudio.textMode') }}
                </button>
                <button
                  type="button"
                  class="inline-flex items-center justify-center gap-2 rounded-2xl border px-3 py-2 text-sm font-medium transition"
                  :class="studioMode === 'image' ? activeTabClass : inactiveTabClass"
                  @click="studioMode = 'image'"
                >
                  <svg class="h-4 w-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-9-8h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
                  </svg>
                  {{ t('imageStudio.imageMode') }}
                </button>
              </div>
            </div>

            <div class="space-y-3 p-4">
              <div
                v-if="studioMode === 'image'"
                class="overflow-hidden rounded-[24px] border border-gray-200 bg-gray-50/90 dark:border-dark-700 dark:bg-dark-900/70"
              >
                <button
                  type="button"
                  class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                  @click="showReferenceSection = !showReferenceSection"
                >
                  <div class="min-w-0">
                    <div class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('imageStudio.sectionReference') }}</div>
                    <div class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                      {{ requestReferenceCount > 0 ? t('imageStudio.sectionReferenceSummary', { count: requestReferenceCount }) : t('imageStudio.sectionReferenceEmpty') }}
                    </div>
                  </div>
                  <svg class="h-4 w-4 flex-shrink-0 text-gray-400 transition" :class="showReferenceSection ? 'rotate-180' : ''" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M19 9l-7 7-7-7" />
                  </svg>
                </button>

                <div v-show="showReferenceSection" class="space-y-3 border-t border-gray-200 px-3 pb-3 pt-2 dark:border-dark-700">
                  <input
                    ref="referenceFileInput"
                    type="file"
                    accept="image/*"
                    multiple
                    class="hidden"
                    @change="handleReferenceFileChange"
                  />

                  <div class="flex items-start justify-between gap-3">
                    <div>
                      <div class="text-sm font-semibold text-gray-900 dark:text-white">
                        {{ t('imageStudio.imageUploadLabel') }}
                      </div>
                      <div class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                        {{ t('imageStudio.imageUploadHint', { count: maxReferenceImageCount, size: formatFileSize(maxReferenceImageSizeBytes) }) }}
                      </div>
                    </div>
                    <button
                      type="button"
                      class="rounded-2xl border border-primary-200 bg-primary-50 px-3 py-2 text-xs font-medium text-primary-700 transition hover:border-primary-300 hover:bg-primary-100 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-200 dark:hover:border-primary-500/40 dark:hover:bg-primary-500/15"
                      @click="openReferenceFilePicker"
                    >
                      {{ t('imageStudio.imageUploadButton') }}
                    </button>
                  </div>

                  <button
                    type="button"
                    class="group flex min-h-[132px] w-full flex-col items-center justify-center rounded-[24px] border border-dashed px-5 py-5 text-center transition"
                    :class="isReferenceDragActive
                      ? 'border-primary-400 bg-primary-50/80 shadow-[0_0_0_4px_rgba(59,130,246,0.08)] dark:border-primary-400 dark:bg-primary-500/10'
                      : 'border-gray-300 bg-white/90 hover:border-primary-300 hover:bg-primary-50/60 dark:border-dark-600 dark:bg-dark-800/80 dark:hover:border-primary-500/40 dark:hover:bg-primary-500/5'"
                    @dragenter="handleReferenceDragEnter"
                    @dragover="handleReferenceDragOver"
                    @dragleave="handleReferenceDragLeave"
                    @drop="handleReferenceDrop"
                    @click="openReferenceFilePicker"
                  >
                    <div class="flex h-12 w-12 items-center justify-center rounded-[18px] border border-primary-200 bg-primary-50 text-primary-600 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-300">
                      <svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M12 16V8m0 0l-3 3m3-3l3 3M4 15.5A2.5 2.5 0 016.5 13H7a5 5 0 019.75-1.5A3.5 3.5 0 1117.5 19H7a3 3 0 01-3-3.5z" />
                      </svg>
                    </div>
                    <div class="mt-3 text-sm font-semibold text-gray-900 dark:text-white">
                      {{ t('imageStudio.imageUploadDropTitle') }}
                    </div>
                    <div class="mt-1 max-w-xs text-xs leading-5 text-gray-500 dark:text-gray-400">
                      {{ isReferenceDragActive ? t('imageStudio.imageUploadDropActiveDesc') : t('imageStudio.imageUploadDropDesc') }}
                    </div>
                  </button>

                  <div v-if="referenceImages.length > 0" class="space-y-3">
                    <div class="flex items-center justify-between gap-3">
                      <div class="text-xs font-medium uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">
                        {{ t('imageStudio.imageReferenceList') }}
                      </div>
                      <button
                        type="button"
                        class="text-xs font-medium text-gray-500 transition hover:text-red-500 dark:text-gray-400 dark:hover:text-red-300"
                        @click="clearReferenceImages()"
                      >
                        {{ t('imageStudio.imageClearAll') }}
                      </button>
                    </div>

                    <div class="grid grid-cols-2 gap-2">
                      <div
                        v-for="image in referenceImages"
                        :key="image.id"
                        class="overflow-hidden rounded-[22px] border border-gray-200 bg-white dark:border-dark-700 dark:bg-dark-800/80"
                      >
                        <div class="aspect-square overflow-hidden bg-gray-100 dark:bg-dark-900">
                          <img :src="image.previewUrl" :alt="image.name" class="h-full w-full object-cover" />
                        </div>
                        <div class="space-y-2 px-3 py-3">
                          <div class="truncate text-xs font-medium text-gray-800 dark:text-gray-100">{{ image.name }}</div>
                          <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ formatFileSize(image.size) }}</div>
                          <button
                            type="button"
                            class="inline-flex rounded-xl border border-gray-200 px-2.5 py-1 text-[11px] font-medium text-gray-600 transition hover:border-red-300 hover:text-red-500 dark:border-dark-600 dark:text-gray-300 dark:hover:border-red-500/40 dark:hover:text-red-300"
                            @click="removeReferenceImage(image.id)"
                          >
                            {{ t('imageStudio.imageRemove') }}
                          </button>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>

              <div
                v-if="studioMode === 'image' && primaryReferenceImage"
                class="overflow-hidden rounded-[24px] border border-gray-200 bg-white/90 dark:border-dark-700 dark:bg-dark-800/80"
              >
                <button
                  type="button"
                  class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                  @click="showMaskSection = !showMaskSection"
                >
                  <div class="min-w-0">
                    <div class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('imageStudio.sectionMask') }}</div>
                    <div class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                      {{ maskHasSelection ? t('imageStudio.maskStatusReady') : t('imageStudio.maskLegendShort') }}
                    </div>
                  </div>
                  <svg class="h-4 w-4 flex-shrink-0 text-gray-400 transition" :class="showMaskSection ? 'rotate-180' : ''" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M19 9l-7 7-7-7" />
                  </svg>
                </button>

                <div v-show="showMaskSection" class="space-y-3 border-t border-gray-200 px-3 pb-3 pt-2 dark:border-dark-700">
                  <div class="flex items-start justify-between gap-3">
                    <div>
                      <div class="text-sm font-semibold text-gray-900 dark:text-white">
                        {{ t('imageStudio.maskEditorLabel') }}
                      </div>
                      <div class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                        {{ t('imageStudio.maskEditorHint') }}
                      </div>
                    </div>
                    <button
                      type="button"
                      class="rounded-xl border border-gray-200 px-3 py-1.5 text-xs font-medium text-gray-600 transition hover:border-primary-300 hover:text-primary-600 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:text-primary-300"
                      :disabled="!maskHasSelection"
                      @click="clearMaskEditor"
                    >
                      {{ t('imageStudio.maskClear') }}
                    </button>
                  </div>

                  <div class="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      class="rounded-full border px-3 py-1.5 text-xs font-medium transition"
                      :class="maskTool === 'paint' ? activeTabClass : inactiveTabClass"
                      @click="maskTool = 'paint'"
                    >
                      {{ t('imageStudio.maskPaint') }}
                    </button>
                    <button
                      type="button"
                      class="rounded-full border px-3 py-1.5 text-xs font-medium transition"
                      :class="maskTool === 'erase' ? activeTabClass : inactiveTabClass"
                      @click="maskTool = 'erase'"
                    >
                      {{ t('imageStudio.maskErase') }}
                    </button>
                    <div class="ml-auto flex min-w-[140px] items-center gap-3 rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 dark:border-dark-600 dark:bg-dark-900">
                      <span class="text-[11px] font-medium uppercase tracking-[0.14em] text-gray-500 dark:text-gray-400">
                        {{ t('imageStudio.maskBrushLabel') }}
                      </span>
                      <input
                        v-model.number="maskBrushSize"
                        type="range"
                        min="12"
                        max="72"
                        step="2"
                        class="mask-brush-slider"
                      />
                      <span class="min-w-[34px] text-right text-xs font-semibold text-primary-600 dark:text-primary-300">
                        {{ maskBrushSize }}
                      </span>
                    </div>
                  </div>

                  <div class="rounded-[24px] border border-gray-200 bg-[#0f1724] p-3 dark:border-dark-700">
                    <div class="mx-auto w-full max-w-[248px]">
                      <div class="relative overflow-hidden rounded-[22px] border border-white/10 bg-black/20 shadow-[0_12px_30px_rgba(15,23,42,0.25)]">
                        <img
                          ref="maskReferenceImage"
                          :src="primaryReferenceImage.previewUrl"
                          :alt="primaryReferenceImage.name"
                          class="block max-h-[280px] w-full select-none object-contain"
                          draggable="false"
                          @load="syncMaskCanvasToReference"
                        />
                        <canvas
                          ref="maskCanvas"
                          class="absolute inset-0 h-full w-full touch-none"
                          :class="maskTool === 'erase' ? 'cursor-cell' : 'cursor-crosshair'"
                          @pointerdown="handleMaskPointerDown"
                          @pointermove="handleMaskPointerMove"
                          @pointerup="handleMaskPointerUp"
                          @pointerleave="handleMaskPointerUp"
                          @pointercancel="handleMaskPointerUp"
                        />
                        <div class="pointer-events-none absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/60 to-transparent px-3 py-2 text-[11px] text-white/80">
                          {{ t('imageStudio.maskOverlayHint') }}
                        </div>
                      </div>
                    </div>
                  </div>

                  <div class="flex flex-wrap items-center gap-2 text-xs">
                    <span class="rounded-full border border-emerald-200 bg-emerald-50 px-2.5 py-1 font-medium text-emerald-700 dark:border-emerald-500/20 dark:bg-emerald-500/10 dark:text-emerald-300">
                      {{ maskHasSelection ? t('imageStudio.maskStatusReady') : t('imageStudio.maskStatusEmpty') }}
                    </span>
                    <span class="text-gray-500 dark:text-gray-400">
                      {{ t('imageStudio.maskLegend') }}
                    </span>
                  </div>
                </div>
              </div>

              <div class="overflow-hidden rounded-[24px] border border-gray-200 bg-white dark:border-dark-700 dark:bg-[#101826]">
                <button
                  type="button"
                  class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                  @click="showPromptSection = !showPromptSection"
                >
                  <div class="min-w-0">
                    <div class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('imageStudio.sectionPrompt') }}</div>
                    <div class="mt-1 line-clamp-1 text-xs text-gray-500 dark:text-gray-400">{{ promptSummary }}</div>
                  </div>
                  <svg class="h-4 w-4 flex-shrink-0 text-gray-400 transition" :class="showPromptSection ? 'rotate-180' : ''" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M19 9l-7 7-7-7" />
                  </svg>
                </button>

                <div v-show="showPromptSection" class="space-y-3 border-t border-gray-200 px-4 pb-4 pt-3 dark:border-dark-700">
                  <TextArea
                    v-model="form.prompt"
                    :label="studioMode === 'image' ? t('imageStudio.editPromptLabel') : t('imageStudio.promptLabel')"
                    :placeholder="studioMode === 'image' ? t('imageStudio.editPromptPlaceholder') : t('imageStudio.promptPlaceholder')"
                    :hint="studioMode === 'image' ? t('imageStudio.editPromptHint') : t('imageStudio.promptHint')"
                    :rows="6"
                  />

                  <div class="space-y-2">
                    <div class="text-xs font-medium uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">
                      {{ t('imageStudio.promptIdeas') }}
                    </div>
                    <div class="flex flex-wrap gap-2">
                      <button
                        v-for="idea in promptIdeas"
                        :key="idea"
                        type="button"
                        class="rounded-full border border-primary-200 bg-primary-50/80 px-3 py-1.5 text-xs font-medium text-primary-700 transition hover:border-primary-300 hover:bg-primary-100 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-200 dark:hover:border-primary-500/40 dark:hover:bg-primary-500/15"
                        @click="form.prompt = idea"
                      >
                        {{ idea }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <div class="overflow-hidden rounded-[24px] border border-gray-200 bg-gray-50/90 dark:border-dark-700 dark:bg-dark-900/70">
                <button
                  type="button"
                  class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                  @click="showAdvancedSection = !showAdvancedSection"
                >
                  <div class="min-w-0">
                    <div class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('imageStudio.sectionAdvanced') }}</div>
                    <div class="mt-1 line-clamp-1 text-xs text-gray-500 dark:text-gray-400">{{ advancedSummary }}</div>
                  </div>
                  <svg class="h-4 w-4 flex-shrink-0 text-gray-400 transition" :class="showAdvancedSection ? 'rotate-180' : ''" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M19 9l-7 7-7-7" />
                  </svg>
                </button>

                <div v-show="showAdvancedSection" class="space-y-4 border-t border-gray-200 px-4 pb-4 pt-3 dark:border-dark-700">
                  <div class="space-y-2">
                    <div class="flex items-center justify-between gap-3">
                      <div>
                        <div class="text-sm font-semibold text-gray-900 dark:text-white">
                          {{ t('imageStudio.modelLabel') }}
                        </div>
                        <div class="text-xs text-gray-500 dark:text-gray-400">
                          {{ t('imageStudio.modelHint') }}
                        </div>
                      </div>
                    </div>
                    <Select
                      v-model="form.model"
                      :options="modelOptions"
                      :placeholder="t('imageStudio.modelPlaceholder')"
                      value-key="value"
                      label-key="label"
                    />
                    <div class="text-xs text-gray-500 dark:text-gray-400">
                      {{ selectedModelMeta?.caption }}
                    </div>
                  </div>

                  <div class="space-y-2">
                    <div class="flex items-center justify-between gap-3">
                      <div>
                        <div class="text-sm font-semibold text-gray-900 dark:text-white">
                          {{ t('imageStudio.ratioLabel') }}
                        </div>
                        <div class="text-xs text-gray-500 dark:text-gray-400">
                          {{ t('imageStudio.ratioHint') }}
                        </div>
                      </div>
                      <div class="text-sm font-semibold text-primary-600 dark:text-primary-300">
                        {{ selectedAspect?.ratio }}
                      </div>
                    </div>

                    <div class="grid grid-cols-5 gap-2">
                      <button
                        v-for="aspect in aspectOptions"
                        :key="aspect.id"
                        type="button"
                        class="group rounded-2xl border px-2 py-2.5 text-left transition"
                        :class="aspect.id === selectedAspectId ? activeAspectClass : inactiveAspectClass"
                        @click="applyAspect(aspect)"
                      >
                        <div class="flex justify-center">
                          <span
                            class="rounded-md border border-current/20 bg-current/5"
                            :style="aspect.previewStyle"
                          ></span>
                        </div>
                        <div class="mt-2 text-center text-[11px] font-medium leading-4">
                          {{ aspect.label }}
                        </div>
                        <div class="mt-1 text-center text-[10px] leading-4 opacity-80">
                          {{ aspect.ratio }}
                        </div>
                      </button>
                    </div>

                    <div class="rounded-2xl border border-primary-200 bg-primary-50/80 px-3 py-3 text-xs leading-5 text-primary-700 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-200">
                      {{ t('imageStudio.ratioPromptHint') }}
                      <span class="font-mono">{{ requestPromptPrefix }}</span>
                    </div>
                  </div>

                  <div class="space-y-2">
                    <div class="flex items-center justify-between gap-3">
                      <div>
                        <div class="text-sm font-semibold text-gray-900 dark:text-white">
                          {{ t('imageStudio.countLabel') }}
                        </div>
                        <div class="text-xs text-gray-500 dark:text-gray-400">
                          {{ t('imageStudio.countHint') }}
                        </div>
                      </div>
                      <div class="text-sm font-semibold text-primary-600 dark:text-primary-300">
                        {{ form.count }}
                      </div>
                    </div>
                    <input
                      v-model.number="form.count"
                      class="image-studio-slider"
                      type="range"
                      min="1"
                      max="4"
                      step="1"
                    />
                    <div class="flex items-center justify-between text-[11px] text-gray-500 dark:text-gray-400">
                      <span>1</span>
                      <span>2</span>
                      <span>3</span>
                      <span>4</span>
                    </div>
                  </div>

                  <div class="space-y-2">
                    <div class="flex items-center justify-between gap-3">
                      <div>
                        <div class="text-sm font-semibold text-gray-900 dark:text-white">
                          {{ t('imageStudio.sizeLabel') }}
                        </div>
                        <div class="text-xs text-gray-500 dark:text-gray-400">
                          {{ t('imageStudio.sizeHint') }}
                        </div>
                      </div>
                    </div>
                    <div class="grid grid-cols-3 gap-2">
                      <button
                        v-for="size in sizeOptions"
                        :key="String(size.value)"
                        type="button"
                        class="rounded-2xl border px-3 py-3 text-left transition"
                        :class="form.size === size.value ? activeSizeClass : inactiveSizeClass"
                        @click="form.size = String(size.value)"
                      >
                        <div class="text-sm font-semibold">
                          {{ size.shortLabel }}
                        </div>
                        <div class="mt-1 text-[11px] opacity-80">
                          {{ size.label }}
                        </div>
                      </button>
                    </div>
                  </div>

                  <div class="space-y-2">
                    <div class="flex items-center justify-between gap-3">
                      <div>
                        <div class="text-sm font-semibold text-gray-900 dark:text-white">
                          {{ t('imageStudio.outputScaleLabel') }}
                        </div>
                        <div class="text-xs text-gray-500 dark:text-gray-400">
                          {{ t('imageStudio.outputScaleHint') }}
                        </div>
                      </div>
                    </div>
                    <div class="grid grid-cols-3 gap-2">
                      <button
                        v-for="scale in outputScaleOptions"
                        :key="scale.value"
                        type="button"
                        class="rounded-2xl border px-3 py-3 text-left transition"
                        :class="form.outputScale === scale.value ? activeSizeClass : inactiveSizeClass"
                        @click="form.outputScale = scale.value"
                      >
                        <div class="text-sm font-semibold">
                          {{ scale.label }}
                        </div>
                        <div class="mt-1 text-[11px] opacity-80">
                          {{ scale.description }}
                        </div>
                      </button>
                    </div>
                  </div>
                </div>
              </div>

              <div class="overflow-hidden rounded-[24px] border border-gray-200 bg-white dark:border-dark-700 dark:bg-[#101826]">
                <button
                  type="button"
                  class="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                  @click="showConnectionSection = !showConnectionSection"
                >
                  <div class="min-w-0">
                    <div class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('imageStudio.sectionConnection') }}</div>
                    <div class="mt-1 line-clamp-1 text-xs text-gray-500 dark:text-gray-400">{{ connectionSummary }}</div>
                  </div>
                  <svg class="h-4 w-4 flex-shrink-0 text-gray-400 transition" :class="showConnectionSection ? 'rotate-180' : ''" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M19 9l-7 7-7-7" />
                  </svg>
                </button>

                <div v-show="showConnectionSection" class="space-y-3 border-t border-gray-200 px-4 pb-4 pt-3 dark:border-dark-700">
                  <template v-if="previewMode">
                    <div class="rounded-2xl border border-primary-200 bg-primary-50/80 px-4 py-3 text-sm leading-6 text-primary-700 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-200">
                      {{ t('imageStudio.previewDirectHint') }}
                    </div>
                    <Input
                      v-model="previewDirect.endpoint"
                      :label="t('imageStudio.previewEndpointLabel')"
                      :placeholder="t('imageStudio.previewEndpointPlaceholder')"
                    />
                    <Input
                      v-model="previewDirect.apiKey"
                      :label="t('imageStudio.previewApiKeyLabel')"
                      :placeholder="t('imageStudio.previewApiKeyPlaceholder')"
                    />
                  </template>

                  <template v-else>
                    <div v-if="keyOptions.length === 0" class="rounded-2xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-300">
                      {{ t('imageStudio.noKeysHint') }}
                    </div>

                    <template v-else>
                      <Select
                        v-model="selectedKeyId"
                        :options="keyOptions"
                        :placeholder="keysLoading ? t('common.loading') : t('imageStudio.selectKeyPlaceholder')"
                        :disabled="keysLoading || keyOptions.length === 0"
                        value-key="value"
                        label-key="label"
                        searchable
                      />
                    </template>

                    <div v-if="selectedKeyMeta" class="rounded-2xl border border-gray-200 bg-gray-50/90 px-4 py-3 dark:border-dark-700 dark:bg-dark-800/90">
                      <div class="flex items-start justify-between gap-3">
                        <div class="min-w-0">
                          <div class="text-xs uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">
                            {{ t('imageStudio.keyLabel') }}
                          </div>
                          <div class="mt-1 truncate text-sm font-semibold text-gray-900 dark:text-white">
                            {{ selectedKeyMeta.name }}
                          </div>
                          <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
                            <span>{{ selectedKeyMeta.groupName || t('imageStudio.unassignedGroup') }}</span>
                            <span class="h-1 w-1 rounded-full bg-gray-300 dark:bg-dark-500"></span>
                            <span>{{ selectedKeyMeta.maskedKey }}</span>
                          </div>
                        </div>
                        <span class="rounded-full px-2.5 py-1 text-xs font-medium" :class="selectedKeyMeta.statusClass">
                          {{ selectedKeyMeta.statusLabel }}
                        </span>
                      </div>
                    </div>
                  </template>
                </div>
              </div>

              <div v-if="errorMessage" class="rounded-2xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-600 dark:border-red-500/20 dark:bg-red-500/10 dark:text-red-300">
                {{ errorMessage }}
              </div>
            </div>
          </section>
        </aside>

        <section class="space-y-4">
          <section class="overflow-hidden rounded-[28px] border border-gray-200 bg-white shadow-sm dark:border-dark-700 dark:bg-[#111827]">
            <div class="border-b border-gray-200 px-4 py-4 dark:border-dark-700">
              <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                <div>
                  <h2 class="text-base font-semibold text-gray-900 dark:text-white">
                    {{ t('imageStudio.resultTitle') }}
                  </h2>
                  <p class="mt-1 text-sm leading-6 text-gray-500 dark:text-gray-400">
                    {{ resultCaption }}
                  </p>
                </div>
                <div class="flex flex-col items-stretch gap-2 sm:items-end">
                  <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
                    <button
                      type="button"
                      class="inline-flex min-h-[44px] items-center justify-center gap-2 rounded-2xl bg-primary-600 px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-primary-700 disabled:cursor-not-allowed disabled:opacity-60 dark:bg-primary-500 dark:hover:bg-primary-400"
                      :disabled="isGenerateDisabled"
                      @click="generateImages"
                    >
                      <span v-if="generating" class="inline-flex items-center gap-2">
                        <LoadingSpinner size="sm" />
                        {{ t('imageStudio.generating') }}
                      </span>
                      <span v-else>{{ t('imageStudio.generateButton') }}</span>
                    </button>
                    <button
                      type="button"
                      class="inline-flex min-h-[44px] items-center justify-center rounded-2xl border border-gray-200 px-4 py-2.5 text-sm font-medium text-gray-700 transition hover:border-primary-300 hover:text-primary-600 disabled:opacity-60 dark:border-dark-600 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:text-primary-300"
                      :disabled="generating"
                      @click="loadRandomPrompt"
                    >
                      {{ t('imageStudio.randomPrompt') }}
                    </button>
                  </div>
                  <div class="flex flex-wrap items-center gap-2 text-xs">
                    <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                      {{ form.model }}
                    </span>
                    <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                      {{ selectedAspect?.ratio }}
                    </span>
                    <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                      {{ form.size }}
                    </span>
                    <span class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300">
                      {{ t('imageStudio.countShort') }} {{ form.count }}
                    </span>
                    <span
                      v-if="studioMode === 'image'"
                      class="rounded-full border border-gray-200 bg-gray-50 px-3 py-1.5 text-gray-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300"
                    >
                      {{ t('imageStudio.referenceCountLabel') }} {{ requestReferenceCount }}
                    </span>
                  </div>
                </div>
              </div>
            </div>

            <div class="p-4">
              <div class="image-stage-grid relative overflow-hidden rounded-[28px] border border-gray-200 bg-[#0d1117] p-4 dark:border-dark-700">
                <div class="absolute inset-0 bg-[radial-gradient(circle_at_top_left,_rgba(59,130,246,0.16),_transparent_38%),radial-gradient(circle_at_bottom_right,_rgba(56,189,248,0.12),_transparent_30%)]"></div>

                <div v-if="generating" class="relative flex min-h-[540px] items-center justify-center rounded-[24px] border border-white/10 bg-black/10">
                  <div class="text-center text-sm text-gray-300">
                    <LoadingSpinner class="mx-auto" />
                    <div class="mt-3">{{ t('imageStudio.generating') }}</div>
                  </div>
                </div>

                <div v-else-if="activeGeneratedImage" class="relative space-y-4">
                  <div class="flex min-h-[540px] items-center justify-center rounded-[24px] border border-white/10 bg-black/10 p-4">
                    <img
                      v-if="!activeGeneratedImage.loadFailed"
                      :src="activeGeneratedImage.displayUrl"
                      :alt="activeGeneratedImage.alt"
                      class="max-h-[72vh] w-auto max-w-full cursor-zoom-in rounded-[22px] object-contain shadow-[0_20px_80px_rgba(0,0,0,0.35)]"
                      @click="openLightbox(activeGeneratedImage)"
                      @error="markImageLoadFailed(activeGeneratedImage.id)"
                    />
                    <div
                      v-else
                      class="flex flex-col items-center justify-center gap-3 px-6 text-center text-sm text-gray-300"
                    >
                      <svg class="h-10 w-10 text-gray-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.7" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2.5-2.5l1.086-1.086a2 2 0 012.828 0L20 14m-9-8h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
                      </svg>
                      <p>{{ t('imageStudio.imageLoadFailed') }}</p>
                      <a
                        :href="activeGeneratedImage.rawUrl || activeGeneratedImage.displayUrl"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="text-primary-300 underline decoration-dashed underline-offset-4"
                      >
                        {{ t('imageStudio.openImageLink') }}
                      </a>
                    </div>
                  </div>

                  <div class="relative rounded-[24px] border border-white/10 bg-black/25 p-4 text-white backdrop-blur">
                    <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                      <div class="min-w-0">
                        <div class="text-[11px] uppercase tracking-[0.18em] text-white/60">
                          {{ activeGeneratedImage.originLabel }}
                        </div>
                        <div class="mt-2 line-clamp-3 text-sm leading-6 text-white/90">
                          {{ activeGeneratedImage.revisedPrompt || form.prompt }}
                        </div>
                        <div class="mt-3 text-xs text-white/60">
                          {{ activeGeneratedImage.meta }}
                        </div>
                      </div>
                      <div class="flex flex-wrap items-center gap-2">
                        <button
                          type="button"
                          class="rounded-2xl border border-white/15 bg-white/5 px-3 py-2 text-xs font-medium text-white transition hover:bg-white/10"
                          @click="downloadImage(activeGeneratedImage)"
                        >
                          {{ t('imageStudio.download') }}
                        </button>
                        <button
                          type="button"
                          class="rounded-2xl border border-white/15 bg-white/5 px-3 py-2 text-xs font-medium text-white transition hover:bg-white/10"
                          @click="copyPrompt(activeGeneratedImage.revisedPrompt || requestPromptPreview)"
                        >
                          {{ t('imageStudio.copyPrompt') }}
                        </button>
                        <button
                          type="button"
                          class="rounded-2xl border border-white/15 bg-white/5 px-3 py-2 text-xs font-medium text-white transition hover:bg-white/10"
                          @click="openLightbox(activeGeneratedImage)"
                        >
                          {{ t('imageStudio.openPreview') }}
                        </button>
                      </div>
                    </div>
                  </div>

                  <div v-if="generatedImages.length > 1" class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                    <button
                      v-for="image in generatedImages"
                      :key="image.id"
                      type="button"
                      class="overflow-hidden rounded-[22px] border text-left transition"
                      :class="image.id === activeImageId ? 'border-primary-400 bg-primary-50/80 dark:border-primary-400 dark:bg-primary-500/10' : 'border-white/10 bg-black/10 hover:border-white/20'"
                      @click="setActiveImage(image.id)"
                    >
                      <div class="aspect-square overflow-hidden bg-black/10">
                        <img
                          v-if="!image.loadFailed"
                          :src="image.displayUrl"
                          :alt="image.alt"
                          class="h-full w-full object-cover"
                          @error="markImageLoadFailed(image.id)"
                        />
                        <div v-else class="flex h-full items-center justify-center text-xs text-gray-300">
                          {{ t('imageStudio.imageLoadFailed') }}
                        </div>
                      </div>
                      <div class="space-y-1 px-3 py-3 text-white">
                        <div class="truncate text-xs font-medium">{{ image.originLabel }}</div>
                        <div class="truncate text-[11px] text-white/60">{{ image.meta }}</div>
                      </div>
                    </button>
                  </div>
                </div>

                <div
                  v-else
                  class="relative flex min-h-[540px] flex-col items-center justify-center rounded-[24px] border border-dashed border-white/15 px-6 text-center"
                >
                  <div class="flex h-16 w-16 items-center justify-center rounded-[22px] border border-white/10 bg-white/5 text-primary-300">
                    <svg class="h-7 w-7" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-9-8h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
                    </svg>
                  </div>
                  <h3 class="mt-5 text-lg font-semibold text-white">
                    {{ emptyStateTitle }}
                  </h3>
                  <p class="mt-2 max-w-xl text-sm leading-6 text-gray-300">
                    {{ emptyStateDescription }}
                  </p>
                </div>
              </div>

              <div class="mt-4 grid gap-4 xl:grid-cols-[minmax(0,1fr),320px]">
                <div class="rounded-[24px] border border-gray-200 bg-gray-50/90 p-4 dark:border-dark-700 dark:bg-dark-900/70">
                  <div class="flex items-center justify-between gap-3">
                    <div>
                      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                        {{ t('imageStudio.requestTitle') }}
                      </h3>
                      <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                        {{ t('imageStudio.requestDesc') }}
                      </p>
                    </div>
                  </div>

                  <div class="mt-4 grid gap-3 md:grid-cols-2 xl:grid-cols-4">
                    <div class="rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800/80">
                      <div class="text-[11px] uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">{{ t('imageStudio.modelLabel') }}</div>
                      <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ form.model }}</div>
                    </div>
                    <div class="rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800/80">
                      <div class="text-[11px] uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">{{ t('imageStudio.ratioLabel') }}</div>
                      <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ selectedAspect?.label }} · {{ selectedAspect?.ratio }}</div>
                    </div>
                    <div class="rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800/80">
                      <div class="text-[11px] uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">{{ t('imageStudio.sizeLabel') }}</div>
                      <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ selectedSizeMeta?.label || form.size }}</div>
                    </div>
                    <div class="rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800/80">
                      <div class="text-[11px] uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">{{ t('imageStudio.countLabel') }}</div>
                      <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ form.count }}</div>
                    </div>
                    <div
                      v-if="studioMode === 'image'"
                      class="rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800/80"
                    >
                      <div class="text-[11px] uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">{{ t('imageStudio.referenceCountLabel') }}</div>
                      <div class="mt-1 text-sm font-semibold text-gray-900 dark:text-white">{{ requestReferenceCount }}</div>
                    </div>
                  </div>

                  <div class="mt-3 rounded-2xl border border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800/80">
                    <div class="text-[11px] uppercase tracking-[0.16em] text-gray-500 dark:text-gray-400">
                      {{ t('imageStudio.requestPromptLabel') }}
                    </div>
                    <div class="mt-2 whitespace-pre-wrap break-words font-mono text-xs leading-6 text-gray-700 dark:text-gray-200">
                      {{ requestPromptPreview }}
                    </div>
                  </div>
                </div>

                <div class="rounded-[24px] border border-gray-200 bg-gray-50/90 p-4 dark:border-dark-700 dark:bg-dark-900/70">
                  <div class="mb-4 flex items-center justify-between gap-3">
                    <div>
                      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                        {{ t('imageStudio.historyTitle') }}
                      </h3>
                      <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
                        {{ t('imageStudio.historyDesc') }}
                      </p>
                    </div>
                    <button
                      type="button"
                      class="rounded-xl border border-gray-200 px-3 py-1.5 text-xs font-medium text-gray-600 transition hover:border-primary-300 hover:text-primary-600 dark:border-dark-600 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:text-primary-300"
                      @click="clearHistory"
                    >
                      {{ t('imageStudio.clearHistory') }}
                    </button>
                  </div>

                  <div v-if="historyItems.length > 0" class="max-h-[72vh] space-y-3 overflow-y-auto pr-1 overscroll-contain">
                    <div
                      v-for="item in historyItems"
                      :key="item.id"
                      class="w-full rounded-2xl border border-gray-200 bg-white px-3 py-3 text-left transition hover:border-primary-300 dark:border-dark-700 dark:bg-dark-800/80 dark:hover:border-primary-500/30"
                      role="button"
                      tabindex="0"
                      @click="restoreHistory(item)"
                      @keydown.enter.prevent="restoreHistory(item)"
                      @keydown.space.prevent="restoreHistory(item)"
                    >
                      <div class="flex items-start gap-3">
                        <div class="flex h-14 w-14 items-center justify-center overflow-hidden rounded-2xl bg-gray-100 dark:bg-dark-900">
                          <img
                            v-if="item.thumbnail"
                            :src="item.thumbnail"
                            alt=""
                            class="h-full w-full object-cover"
                          />
                          <svg v-else class="h-5 w-5 text-gray-400 dark:text-dark-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-9-8h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
                          </svg>
                        </div>
                        <div class="min-w-0 flex-1">
                          <div class="flex flex-wrap items-center gap-2">
                            <span class="rounded-full bg-gray-100 px-2.5 py-1 text-[11px] font-medium text-gray-700 dark:bg-dark-900 dark:text-gray-200">
                              {{ item.model }}
                            </span>
                            <span class="rounded-full bg-gray-100 px-2.5 py-1 text-[11px] font-medium text-gray-700 dark:bg-dark-900 dark:text-gray-200">
                              {{ item.aspectLabel }}
                            </span>
                            <span class="text-xs text-gray-500 dark:text-gray-400">
                              {{ formatRelativeTime(item.createdAt) }}
                            </span>
                          </div>
                          <div class="mt-2 line-clamp-2 text-sm leading-6 text-gray-700 dark:text-gray-200">
                            {{ item.prompt }}
                          </div>
                          <div class="mt-2 flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
                            <span>{{ item.keyName }}</span>
                            <span class="rounded-full bg-primary-50 px-2.5 py-1 font-medium text-primary-700 dark:bg-primary-500/10 dark:text-primary-200">
                              {{ item.mode === 'image' ? t('imageStudio.imageMode') : t('imageStudio.textMode') }}
                            </span>
                            <span class="rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-700 dark:bg-dark-900 dark:text-gray-200">
                              {{ t('imageStudio.countShort') }} {{ item.imageCount || item.count || 1 }}
                            </span>
                            <span
                              v-if="item.mode === 'image'"
                              class="rounded-full bg-gray-100 px-2.5 py-1 font-medium text-gray-700 dark:bg-dark-900 dark:text-gray-200"
                            >
                              {{ t('imageStudio.referenceCountLabel') }} {{ item.referenceCount || 0 }}
                            </span>
                          </div>
                          <div class="mt-3 grid grid-cols-3 gap-2">
                            <button
                              type="button"
                              class="inline-flex min-h-[34px] items-center justify-center rounded-xl border border-gray-200 px-2 py-1.5 text-[11px] font-medium text-gray-600 transition hover:border-primary-300 hover:text-primary-600 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:text-primary-300"
                              :disabled="!(item.images && item.images.length > 0)"
                              @click.stop="openHistoryPreview(item)"
                            >
                              {{ t('imageStudio.openPreview') }}
                            </button>
                            <button
                              type="button"
                              class="inline-flex min-h-[34px] items-center justify-center rounded-xl border border-gray-200 px-2 py-1.5 text-[11px] font-medium text-gray-600 transition hover:border-primary-300 hover:text-primary-600 disabled:cursor-not-allowed disabled:opacity-50 dark:border-dark-600 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:text-primary-300"
                              :disabled="!(item.images && item.images.length > 0)"
                              @click.stop="downloadHistoryImage(item)"
                            >
                              {{ t('imageStudio.download') }}
                            </button>
                            <button
                              type="button"
                              class="inline-flex min-h-[34px] items-center justify-center rounded-xl border border-gray-200 px-2 py-1.5 text-[11px] font-medium text-gray-600 transition hover:border-red-300 hover:text-red-500 dark:border-dark-600 dark:text-gray-300 dark:hover:border-red-500/40 dark:hover:text-red-300"
                              @click.stop="removeHistoryItem(item.id)"
                            >
                              {{ t('imageStudio.historyDelete') }}
                            </button>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>

                  <div
                    v-else
                    class="rounded-2xl border border-dashed border-gray-300 bg-white/70 px-6 py-10 text-center text-sm text-gray-500 dark:border-dark-600 dark:bg-dark-800/50 dark:text-gray-400"
                  >
                    {{ t('imageStudio.noHistory') }}
                  </div>
                </div>
              </div>
            </div>
          </section>
        </section>
      </div>
    </div>

    <Teleport to="body">
      <Transition name="fade">
        <div
          v-if="lightboxImage"
          class="fixed inset-0 z-[100] flex items-center justify-center bg-black/85 p-4"
          @click.self="lightboxImage = null"
        >
          <button
            type="button"
            class="absolute right-4 top-4 rounded-full bg-black/45 p-2 text-white transition hover:bg-black/65"
            @click="lightboxImage = null"
          >
            <svg class="h-5 w-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
          <div class="max-h-[92vh] max-w-[94vw] overflow-hidden rounded-[28px] border border-white/10 bg-[#0f1724] shadow-2xl">
            <img
              :src="lightboxImage.displayUrl"
              :alt="lightboxImage.alt"
              class="max-h-[78vh] max-w-[94vw] object-contain"
            />
            <div class="border-t border-white/10 px-4 py-3 text-white">
              <div class="text-xs uppercase tracking-[0.16em] text-white/50">
                {{ lightboxImage.originLabel }}
              </div>
              <div class="mt-2 text-sm leading-6 text-white/90">
                {{ lightboxImage.revisedPrompt || requestPromptPreview }}
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import TextArea from '@/components/common/TextArea.vue'
import Input from '@/components/common/Input.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { keysAPI } from '@/api'
import {
  generateImageEditsWithApiKey,
  generateImageEditsWithDirectEndpoint,
  generateImagesWithApiKey,
  generateImagesWithDirectEndpoint
} from '@/api/images'
import type { ApiKey } from '@/types'

interface ComposerForm {
  model: string
  size: string
  outputScale: 'original' | '2k' | '4k'
  prompt: string
  count: number
}

interface AspectOption {
  id: string
  label: string
  ratio: string
  recommendedSize: string
  previewStyle: string
}

interface SizeOption extends SelectOption {
  shortLabel: string
}

interface OutputScaleOption {
  value: ComposerForm['outputScale']
  label: string
  description: string
}

interface GeneratedImageCard {
  id: string
  displayUrl: string
  rawUrl?: string
  alt: string
  revisedPrompt?: string
  originLabel: string
  meta: string
  loadFailed?: boolean
}

interface HistoryImageAsset {
  id: string
  displayUrl: string
  rawUrl?: string
  alt: string
  revisedPrompt?: string
  originLabel: string
  meta: string
}

interface HistoryItem {
  id: string
  mode?: 'text' | 'image'
  prompt: string
  model: string
  size: string
  outputScale?: ComposerForm['outputScale']
  count: number
  aspectId: string
  aspectLabel: string
  referenceCount?: number
  createdAt: string
  keyName: string
  imageCount: number
  thumbnail?: string
  images?: HistoryImageAsset[]
}

interface KeyMeta {
  id: number
  name: string
  maskedKey: string
  groupName: string
  statusLabel: string
  statusClass: string
}

interface PreviewDirectConfig {
  endpoint: string
  apiKey: string
}

interface ReferenceImageAsset {
  id: string
  file: File
  previewUrl: string
  name: string
  size: number
}

interface MaskPoint {
  x: number
  y: number
}

const props = withDefaults(defineProps<{ previewMode?: boolean }>(), {
  previewMode: false
})

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const previewMode = computed(() => props.previewMode)
const studioMode = ref<'text' | 'image'>('text')
const keysLoading = ref(false)
const generating = ref(false)
const errorMessage = ref('')
const selectedKeyId = ref<number | null>(null)
const selectedAspectId = ref('square')
const availableKeys = ref<ApiKey[]>([])
const generatedImages = ref<GeneratedImageCard[]>([])
const historyItems = ref<HistoryItem[]>([])
const lightboxImage = ref<GeneratedImageCard | null>(null)
const activeImageId = ref<string | null>(null)
const lastResultBaseUrl = ref(window.location.origin)
const referenceImages = ref<ReferenceImageAsset[]>([])
const referenceFileInput = ref<HTMLInputElement | null>(null)
const isReferenceDragActive = ref(false)
const maskCanvas = ref<HTMLCanvasElement | null>(null)
const maskReferenceImage = ref<HTMLImageElement | null>(null)
const maskBrushSize = ref(26)
const maskTool = ref<'paint' | 'erase'>('paint')
const maskHasSelection = ref(false)
const maskIsDrawing = ref(false)
const maskPointerId = ref<number | null>(null)
const showReferenceSection = ref(true)
const showMaskSection = ref(true)
const showPromptSection = ref(true)
const showAdvancedSection = ref(false)
const showConnectionSection = ref(false)
const previewDirect = reactive<PreviewDirectConfig>({
  endpoint: 'http://127.0.0.1:19191/v1/images/generations',
  apiKey: 'mock-openai-image-key'
})
const maxReferenceImageCount = 4
const maxReferenceImageSizeBytes = 10 * 1024 * 1024
let maskStrokeStart: MaskPoint | null = null
let maskMapCanvas: HTMLCanvasElement | null = null
let maskMapContext: CanvasRenderingContext2D | null = null

const form = reactive<ComposerForm>({
  model: 'gpt-image-2',
  size: '1024x1024',
  outputScale: 'original',
  prompt: '',
  count: 1
})

const modelOptions = computed<Array<SelectOption & { caption: string }>>(() => [
  { value: 'gpt-image-2', label: 'gpt-image-2', caption: t('imageStudio.modelGptImage2') },
  { value: 'gpt-image-1.5', label: 'gpt-image-1.5', caption: t('imageStudio.modelGptImage15') },
  { value: 'gpt-image-1', label: 'gpt-image-1', caption: t('imageStudio.modelGptImage1') }
])

const sizeOptions = computed<SizeOption[]>(() => [
  { value: '1024x1024', label: '1024 × 1024', shortLabel: t('imageStudio.sizeSquareShort') },
  { value: '1536x1024', label: '1536 × 1024', shortLabel: t('imageStudio.sizeLandscapeShort') },
  { value: '1024x1536', label: '1024 × 1536', shortLabel: t('imageStudio.sizePortraitShort') }
])

const outputScaleOptions = computed<OutputScaleOption[]>(() => [
  { value: 'original', label: t('imageStudio.outputScaleOriginal'), description: t('imageStudio.outputScaleOriginalHint') },
  { value: '2k', label: t('imageStudio.outputScale2k'), description: t('imageStudio.outputScale2kHint') },
  { value: '4k', label: t('imageStudio.outputScale4k'), description: t('imageStudio.outputScale4kHint') }
])

const aspectOptions = computed<AspectOption[]>(() => [
  { id: 'square', label: t('imageStudio.aspectSquare'), ratio: '1:1', recommendedSize: '1024x1024', previewStyle: 'width:38px;height:38px' },
  { id: 'landscape54', label: t('imageStudio.aspectLandscape54'), ratio: '5:4', recommendedSize: '1536x1024', previewStyle: 'width:40px;height:32px' },
  { id: 'story916', label: t('imageStudio.aspectStory916'), ratio: '9:16', recommendedSize: '1024x1536', previewStyle: 'width:26px;height:40px' },
  { id: 'ultra219', label: t('imageStudio.aspectUltra219'), ratio: '21:9', recommendedSize: '1536x1024', previewStyle: 'width:42px;height:18px' },
  { id: 'wide169', label: t('imageStudio.aspectWide169'), ratio: '16:9', recommendedSize: '1536x1024', previewStyle: 'width:42px;height:24px' },
  { id: 'landscape43', label: t('imageStudio.aspectLandscape43'), ratio: '4:3', recommendedSize: '1536x1024', previewStyle: 'width:40px;height:30px' },
  { id: 'landscape32', label: t('imageStudio.aspectLandscape32'), ratio: '3:2', recommendedSize: '1536x1024', previewStyle: 'width:42px;height:28px' },
  { id: 'portrait45', label: t('imageStudio.aspectPortrait45'), ratio: '4:5', recommendedSize: '1024x1536', previewStyle: 'width:32px;height:40px' },
  { id: 'portrait34', label: t('imageStudio.aspectPortrait34'), ratio: '3:4', recommendedSize: '1024x1536', previewStyle: 'width:30px;height:40px' },
  { id: 'portrait23', label: t('imageStudio.aspectPortrait23'), ratio: '2:3', recommendedSize: '1024x1536', previewStyle: 'width:28px;height:40px' }
])

const promptIdeas = computed(() =>
  studioMode.value === 'image'
    ? [
        t('imageStudio.editIdeaRestyle'),
        t('imageStudio.editIdeaBackground'),
        t('imageStudio.editIdeaProduct'),
        t('imageStudio.editIdeaPoster')
      ]
    : [
        t('imageStudio.promptIdeaPoster'),
        t('imageStudio.promptIdeaPortrait'),
        t('imageStudio.promptIdeaProduct'),
        t('imageStudio.promptIdeaIllustration')
      ]
)

const keyOptions = computed<SelectOption[]>(() =>
  availableKeys.value.map((key) => ({
    value: key.id,
    label: `${key.name} · ${key.group?.name || t('imageStudio.unassignedGroup')}`
  }))
)

const selectedKey = computed<ApiKey | null>(() => availableKeys.value.find((key) => key.id === selectedKeyId.value) || null)
const selectedAspect = computed(() => aspectOptions.value.find((item) => item.id === selectedAspectId.value) || aspectOptions.value[0])
const selectedSizeMeta = computed(() => sizeOptions.value.find((item) => item.value === form.size) || null)
const selectedOutputScaleMeta = computed(() => outputScaleOptions.value.find((item) => item.value === form.outputScale) || outputScaleOptions.value[0])
const selectedModelMeta = computed(() => modelOptions.value.find((item) => item.value === form.model) || null)
const currentEndpointPath = computed(() => (studioMode.value === 'image' ? '/v1/images/edits' : '/v1/images/generations'))
const resolvedDirectEndpoint = computed(() => resolveEndpointForStudioMode(previewDirect.endpoint.trim(), studioMode.value))
const endpointBadgeText = computed(() => (previewMode.value ? resolvedDirectEndpoint.value || currentEndpointPath.value : currentEndpointPath.value))
const primaryReferenceImage = computed(() => referenceImages.value[0] || null)

const selectedKeyMeta = computed<KeyMeta | null>(() => {
  if (!selectedKey.value) return null
  return {
    id: selectedKey.value.id,
    name: selectedKey.value.name,
    maskedKey: maskKey(selectedKey.value.key),
    groupName: selectedKey.value.group?.name || '',
    statusLabel: t(`common.${selectedKey.value.status === 'inactive' ? 'inactive' : selectedKey.value.status === 'quota_exhausted' ? 'warning' : selectedKey.value.status === 'expired' ? 'disabled' : 'active'}`),
    statusClass:
      selectedKey.value.status === 'active'
        ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300'
        : selectedKey.value.status === 'inactive'
          ? 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
          : 'bg-amber-100 text-amber-700 dark:bg-amber-500/20 dark:text-amber-300'
  }
})

const requestPromptPrefix = computed(() => `Make the aspect ratio ${selectedAspect.value.ratio},`)
const requestPromptPreview = computed(() => buildPromptPayload())
const requestReferenceCount = computed(() => referenceImages.value.length)
const emptyStateTitle = computed(() => (studioMode.value === 'image' ? t('imageStudio.imageEmptyTitle') : t('imageStudio.emptyTitle')))
const emptyStateDescription = computed(() => (studioMode.value === 'image' ? t('imageStudio.imageEmptyDesc') : t('imageStudio.emptyDesc')))
const promptSummary = computed(() => form.prompt.trim() || t('imageStudio.sectionPromptEmpty'))
const advancedSummary = computed(() => `${form.model} · ${selectedAspect.value.ratio} · ${form.size} · ${selectedOutputScaleMeta.value.label} · ${t('imageStudio.countShort')} ${form.count}`)
const connectionSummary = computed(() => {
  if (previewMode.value) {
    return previewDirect.endpoint.trim() || t('imageStudio.sectionConnectionPreview')
  }
  if (selectedKeyMeta.value) {
    const keyLabel = selectedKeyMeta.value.groupName
      ? `${selectedKeyMeta.value.name} · ${selectedKeyMeta.value.groupName}`
      : selectedKeyMeta.value.name
    return `${t('imageStudio.sectionConnectionSiteOnly')} · ${keyLabel}`
  }
  return keyOptions.value.length === 0 ? t('imageStudio.noKeysHint') : t('imageStudio.sectionConnectionEmpty')
})

const resultCaption = computed(() => {
  if (generating.value) return t('imageStudio.generatingCaption')
  if (generatedImages.value.length > 0) {
    return t(studioMode.value === 'image' ? 'imageStudio.generatedEditCaption' : 'imageStudio.generatedCaption', { count: generatedImages.value.length })
  }
  return t('imageStudio.resultDesc')
})

const activeGeneratedImage = computed<GeneratedImageCard | null>(() => {
  if (generatedImages.value.length === 0) return null
  if (!activeImageId.value) return generatedImages.value[0] || null
  return generatedImages.value.find((image) => image.id === activeImageId.value) || generatedImages.value[0] || null
})

const isGenerateDisabled = computed(() => {
  const missingDirectConfig = previewMode.value && (!previewDirect.endpoint.trim() || !previewDirect.apiKey.trim())
  const missingKeySelection = !previewMode.value && !selectedKey.value
  const missingReferenceImages = studioMode.value === 'image' && referenceImages.value.length === 0
  return generating.value || missingKeySelection || missingDirectConfig || !form.prompt.trim() || missingReferenceImages
})

const historyStorageKey = computed(() => `image-studio-history:${previewMode.value ? 'preview' : authStore.user?.id || 'guest'}`)
const previewDirectStorageKey = 'image-studio-preview-direct-config'
const maxPersistedImageURLLength = 160000

const activeTabClass =
  'border-primary-300 bg-primary-50 text-primary-700 dark:border-primary-500/40 dark:bg-primary-500/10 dark:text-primary-200'
const inactiveTabClass =
  'border-gray-200 bg-white text-gray-600 hover:border-primary-300 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:text-primary-300'
const activeAspectClass =
  'border-primary-300 bg-primary-50 text-primary-700 shadow-sm dark:border-primary-500/40 dark:bg-primary-500/10 dark:text-primary-200'
const inactiveAspectClass =
  'border-gray-200 bg-white text-gray-600 hover:border-primary-300 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300 dark:hover:border-primary-500/40 dark:hover:text-primary-300'
const activeSizeClass =
  'border-primary-300 bg-primary-50 text-primary-700 dark:border-primary-500/40 dark:bg-primary-500/10 dark:text-primary-200'
const inactiveSizeClass =
  'border-gray-200 bg-white text-gray-700 hover:border-primary-300 hover:text-primary-600 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200 dark:hover:border-primary-500/40 dark:hover:text-primary-300'

onMounted(async () => {
  loadPreviewDirectConfig()
  window.addEventListener('resize', syncMaskCanvasToReference)
  if (previewMode.value) {
    seedPreviewState()
    return
  }
  loadHistory()
  await loadKeys()
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', syncMaskCanvasToReference)
  clearReferenceImages(false)
})

watch(
  () => primaryReferenceImage.value?.id || '',
  async (nextId, previousId) => {
    if (nextId === previousId) return
    resetMaskEditor()
    showMaskSection.value = Boolean(nextId)
    if (!nextId) return
    await nextTick()
    syncMaskCanvasToReference()
  }
)

watch(
  () => studioMode.value,
  async (mode) => {
    if (mode !== 'image') {
      stopMaskDrawing()
      showReferenceSection.value = true
      showMaskSection.value = false
      showPromptSection.value = true
      showAdvancedSection.value = false
      showConnectionSection.value = false
      return
    }
    showReferenceSection.value = true
    showMaskSection.value = Boolean(primaryReferenceImage.value)
    showPromptSection.value = true
    showAdvancedSection.value = false
    showConnectionSection.value = false
    await nextTick()
    syncMaskCanvasToReference()
  }
)

async function loadKeys() {
  keysLoading.value = true
  try {
    const response = await keysAPI.list(1, 100, { status: 'active' })
    availableKeys.value = response.items.filter((item) => item.group?.platform === 'openai')
    if (!selectedKeyId.value && availableKeys.value.length > 0) {
      selectedKeyId.value = availableKeys.value[0].id
    }
  } catch (error) {
    console.error('Failed to load image studio keys', error)
    appStore.showError(t('imageStudio.loadKeysFailed'))
  } finally {
    keysLoading.value = false
  }
}

function seedPreviewState() {
  availableKeys.value = []
  selectedKeyId.value = null
  form.prompt = t('imageStudio.previewPrompt')
  form.count = 1
  generatedImages.value = []
  activeImageId.value = null
  historyItems.value = []
}

function loadPreviewDirectConfig() {
  try {
    const raw = localStorage.getItem(previewDirectStorageKey)
    if (!raw) return
    const parsed = JSON.parse(raw) as Partial<PreviewDirectConfig>
    if (typeof parsed.endpoint === 'string' && parsed.endpoint.trim()) {
      previewDirect.endpoint = parsed.endpoint.trim()
    }
    if (typeof parsed.apiKey === 'string' && parsed.apiKey.trim()) {
      previewDirect.apiKey = parsed.apiKey.trim()
    }
  } catch {
    // ignore malformed local preview config
  }
}

function persistPreviewDirectConfig() {
  localStorage.setItem(previewDirectStorageKey, JSON.stringify(previewDirect))
}

function applyAspect(aspect: AspectOption) {
  selectedAspectId.value = aspect.id
  form.size = aspect.recommendedSize
}

function buildPromptPayload(): string {
  const prompt = form.prompt.trim()
  if (!prompt) return requestPromptPrefix.value
  return `${requestPromptPrefix.value}\n${prompt}`
}

function openReferenceFilePicker() {
  referenceFileInput.value?.click()
}

function handleReferenceDragOver(event: DragEvent) {
  event.preventDefault()
  isReferenceDragActive.value = true
}

function handleReferenceDragEnter(event: DragEvent) {
  event.preventDefault()
  isReferenceDragActive.value = true
}

function handleReferenceDragLeave(event: DragEvent) {
  event.preventDefault()
  const nextTarget = event.relatedTarget as Node | null
  const currentTarget = event.currentTarget as Node | null
  if (currentTarget && nextTarget && currentTarget.contains(nextTarget)) {
    return
  }
  isReferenceDragActive.value = false
}

function handleReferenceDrop(event: DragEvent) {
  event.preventDefault()
  isReferenceDragActive.value = false
  const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : []
  if (files.length > 0) {
    addReferenceImages(files)
  }
}

function handleReferenceFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const files = input.files ? Array.from(input.files) : []
  if (files.length > 0) {
    addReferenceImages(files)
  }
  input.value = ''
}

function addReferenceImages(files: File[]) {
  const remaining = Math.max(0, maxReferenceImageCount - referenceImages.value.length)
  if (remaining <= 0) {
    appStore.showError(t('imageStudio.imageUploadTooMany', { count: maxReferenceImageCount }))
    return
  }

  const accepted = files.slice(0, remaining)
  if (files.length > remaining) {
    appStore.showError(t('imageStudio.imageUploadTooMany', { count: maxReferenceImageCount }))
  }

  accepted.forEach((file) => {
    if (!file.type.startsWith('image/')) {
      appStore.showError(t('imageStudio.imageUploadTypeError'))
      return
    }
    if (file.size > maxReferenceImageSizeBytes) {
      appStore.showError(t('imageStudio.imageUploadTooLarge', { size: formatFileSize(maxReferenceImageSizeBytes) }))
      return
    }

    referenceImages.value.push({
      id: `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
      file,
      previewUrl: URL.createObjectURL(file),
      name: file.name,
      size: file.size
    })
  })
}

function removeReferenceImage(id: string) {
  const isPrimary = primaryReferenceImage.value?.id === id
  const target = referenceImages.value.find((item) => item.id === id)
  if (target) {
    URL.revokeObjectURL(target.previewUrl)
  }
  referenceImages.value = referenceImages.value.filter((item) => item.id !== id)
  if (isPrimary) {
    resetMaskEditor()
  }
}

function clearReferenceImages(resetInput = true) {
  resetMaskEditor()
  referenceImages.value.forEach((item) => {
    URL.revokeObjectURL(item.previewUrl)
  })
  referenceImages.value = []
  isReferenceDragActive.value = false
  if (resetInput && referenceFileInput.value) {
    referenceFileInput.value.value = ''
  }
}

function formatFileSize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  }
  if (bytes >= 1024) {
    return `${Math.round(bytes / 1024)} KB`
  }
  return `${bytes} B`
}

function ensureMaskMapCanvas(width: number, height: number) {
  if (!maskMapCanvas) {
    maskMapCanvas = document.createElement('canvas')
  }
  if (maskMapCanvas.width !== width || maskMapCanvas.height !== height) {
    maskMapCanvas.width = width
    maskMapCanvas.height = height
  }
  maskMapContext = maskMapCanvas.getContext('2d')
}

function resetMaskEditor() {
  stopMaskDrawing()
  maskHasSelection.value = false
  maskMapContext?.clearRect(0, 0, maskMapCanvas?.width || 0, maskMapCanvas?.height || 0)
  clearMaskPreview()
}

function clearMaskEditor() {
  resetMaskEditor()
}

function clearMaskPreview() {
  const canvas = maskCanvas.value
  if (!canvas) return
  const context = canvas.getContext('2d')
  if (!context) return
  context.setTransform(1, 0, 0, 1, 0, 0)
  context.clearRect(0, 0, canvas.width, canvas.height)
}

function syncMaskCanvasToReference() {
  const image = maskReferenceImage.value
  const canvas = maskCanvas.value
  if (!image || !canvas || !primaryReferenceImage.value || studioMode.value !== 'image') {
    return
  }

  const rect = image.getBoundingClientRect()
  const naturalWidth = image.naturalWidth || Math.round(rect.width)
  const naturalHeight = image.naturalHeight || Math.round(rect.height)
  if (!rect.width || !rect.height || !naturalWidth || !naturalHeight) {
    return
  }

  ensureMaskMapCanvas(naturalWidth, naturalHeight)

  const devicePixelRatio = window.devicePixelRatio || 1
  canvas.width = Math.max(1, Math.round(rect.width * devicePixelRatio))
  canvas.height = Math.max(1, Math.round(rect.height * devicePixelRatio))
  canvas.style.width = `${rect.width}px`
  canvas.style.height = `${rect.height}px`

  redrawMaskPreview()
}

function redrawMaskPreview() {
  const canvas = maskCanvas.value
  const image = maskReferenceImage.value
  if (!canvas || !image) return

  const context = canvas.getContext('2d')
  if (!context) return

  const width = parseFloat(canvas.style.width || '0') || image.clientWidth
  const height = parseFloat(canvas.style.height || '0') || image.clientHeight
  const devicePixelRatio = window.devicePixelRatio || 1

  context.setTransform(devicePixelRatio, 0, 0, devicePixelRatio, 0, 0)
  context.clearRect(0, 0, width, height)

  if (!maskMapCanvas || !maskHasSelection.value) {
    return
  }

  context.save()
  context.globalAlpha = 0.88
  context.drawImage(maskMapCanvas, 0, 0, width, height)
  context.globalCompositeOperation = 'source-in'
  context.fillStyle = 'rgba(45, 212, 191, 0.85)'
  context.fillRect(0, 0, width, height)
  context.restore()
}

function stopMaskDrawing() {
  if (maskPointerId.value !== null && maskCanvas.value?.hasPointerCapture(maskPointerId.value)) {
    maskCanvas.value.releasePointerCapture(maskPointerId.value)
  }
  maskPointerId.value = null
  maskIsDrawing.value = false
  maskStrokeStart = null
}

function getMaskStrokePoint(event: PointerEvent): MaskPoint | null {
  const canvas = maskCanvas.value
  const image = maskReferenceImage.value
  if (!canvas || !image || !maskMapCanvas) return null

  const rect = canvas.getBoundingClientRect()
  if (!rect.width || !rect.height) return null

  const x = Math.min(Math.max(event.clientX - rect.left, 0), rect.width)
  const y = Math.min(Math.max(event.clientY - rect.top, 0), rect.height)

  return {
    x: (x / rect.width) * maskMapCanvas.width,
    y: (y / rect.height) * maskMapCanvas.height
  }
}

function getMaskBrushSizeForCanvas(): number {
  const canvas = maskCanvas.value
  if (!canvas || !maskMapCanvas) {
    return maskBrushSize.value
  }
  const rect = canvas.getBoundingClientRect()
  if (!rect.width || !rect.height) {
    return maskBrushSize.value
  }
  const scale = (maskMapCanvas.width / rect.width + maskMapCanvas.height / rect.height) / 2
  return Math.max(6, maskBrushSize.value * scale)
}

function paintMaskSegment(start: MaskPoint, end: MaskPoint) {
  if (!maskMapContext || !maskMapCanvas) return

  const brushSize = getMaskBrushSizeForCanvas()
  maskMapContext.save()
  maskMapContext.lineCap = 'round'
  maskMapContext.lineJoin = 'round'
  maskMapContext.lineWidth = brushSize
  maskMapContext.beginPath()
  maskMapContext.moveTo(start.x, start.y)
  maskMapContext.lineTo(end.x, end.y)
  if (maskTool.value === 'paint') {
    maskMapContext.globalCompositeOperation = 'source-over'
    maskMapContext.strokeStyle = '#ffffff'
  } else {
    maskMapContext.globalCompositeOperation = 'destination-out'
    maskMapContext.strokeStyle = 'rgba(0,0,0,1)'
  }
  maskMapContext.stroke()
  maskMapContext.restore()

  maskHasSelection.value = hasMaskSelection()
  redrawMaskPreview()
}

function hasMaskSelection(): boolean {
  if (!maskMapCanvas || !maskMapContext) return false
  const { data } = maskMapContext.getImageData(0, 0, maskMapCanvas.width, maskMapCanvas.height)
  for (let index = 3; index < data.length; index += 4) {
    if (data[index] > 0) {
      return true
    }
  }
  return false
}

function handleMaskPointerDown(event: PointerEvent) {
  if (!primaryReferenceImage.value || studioMode.value !== 'image') return
  const point = getMaskStrokePoint(event)
  if (!point) return
  maskPointerId.value = event.pointerId
  maskCanvas.value?.setPointerCapture(event.pointerId)
  maskIsDrawing.value = true
  maskStrokeStart = point
  paintMaskSegment(point, point)
}

function handleMaskPointerMove(event: PointerEvent) {
  if (!maskIsDrawing.value) return
  const point = getMaskStrokePoint(event)
  if (!point) return
  paintMaskSegment(maskStrokeStart || point, point)
  maskStrokeStart = point
}

function handleMaskPointerUp(event: PointerEvent) {
  if (maskPointerId.value !== null && maskCanvas.value?.hasPointerCapture(maskPointerId.value)) {
    maskCanvas.value.releasePointerCapture(maskPointerId.value)
  }
  if (maskPointerId.value === event.pointerId) {
    stopMaskDrawing()
  }
}

async function buildMaskFile(): Promise<File | null> {
  if (!maskHasSelection.value || !maskMapCanvas) {
    return null
  }

  const exportCanvas = document.createElement('canvas')
  exportCanvas.width = maskMapCanvas.width
  exportCanvas.height = maskMapCanvas.height
  const exportContext = exportCanvas.getContext('2d')
  if (!exportContext) {
    return null
  }

  exportContext.fillStyle = '#000000'
  exportContext.fillRect(0, 0, exportCanvas.width, exportCanvas.height)
  exportContext.globalCompositeOperation = 'destination-out'
  exportContext.drawImage(maskMapCanvas, 0, 0)

  const blob = await new Promise<Blob | null>((resolve) => exportCanvas.toBlob(resolve, 'image/png'))
  if (!blob) {
    return null
  }

  return new File([blob], `image-mask-${Date.now()}.png`, { type: 'image/png' })
}

async function generateImages() {
  errorMessage.value = ''
  generating.value = true
  generatedImages.value = []

  try {
    const requestPrompt = buildPromptPayload()
    const directEndpoint = resolvedDirectEndpoint.value

    if (studioMode.value === 'image') {
      if (referenceImages.value.length === 0) {
        throw new Error(t('imageStudio.imageSelectFirst'))
      }

      const mask = await buildMaskFile()

      if (previewMode.value) {
        persistPreviewDirectConfig()
        lastResultBaseUrl.value = resolveImageResultBaseURL(directEndpoint)
        const response = await generateImageEditsWithDirectEndpoint(directEndpoint, previewDirect.apiKey.trim(), {
          model: form.model,
          prompt: requestPrompt,
          images: referenceImages.value.map((item) => item.file),
          mask,
          n: form.count,
    size: form.size,
          sub2api_output_scale: form.outputScale,
          response_format: 'b64_json'
        })

        const normalized = response.data
          .map((item, index) => normalizeGeneratedImage(item, index, lastResultBaseUrl.value))
          .filter((item): item is GeneratedImageCard => item !== null)

        if (normalized.length === 0) {
          throw new Error(t('imageStudio.emptyResponse'))
        }

        generatedImages.value = normalized
        activeImageId.value = generatedImages.value[0]?.id || null
        pushHistory()
        appStore.showSuccess(t('imageStudio.generateEditSuccess'))
        return
      }

      if (!selectedKey.value) {
        throw new Error(t('imageStudio.selectKeyFirst'))
      }

      const response = await generateImageEditsWithApiKey(selectedKey.value.key, {
        model: form.model,
        prompt: requestPrompt,
        images: referenceImages.value.map((item) => item.file),
        mask,
        n: form.count,
        size: form.size,
        sub2api_output_scale: form.outputScale,
        response_format: 'b64_json'
      })

      lastResultBaseUrl.value = resolveImageResultBaseURL()
      const normalized = response.data
        .map((item, index) => normalizeGeneratedImage(item, index, lastResultBaseUrl.value))
        .filter((item): item is GeneratedImageCard => item !== null)

      if (normalized.length === 0) {
        throw new Error(t('imageStudio.emptyResponse'))
      }

      generatedImages.value = normalized
      activeImageId.value = normalized[0]?.id || null
      pushHistory()
      appStore.showSuccess(t('imageStudio.generateEditSuccess'))
      return
    }

    if (previewMode.value) {
      persistPreviewDirectConfig()
      lastResultBaseUrl.value = resolveImageResultBaseURL(directEndpoint)
      const response = await generateImagesWithDirectEndpoint(directEndpoint, previewDirect.apiKey.trim(), {
        model: form.model,
        prompt: requestPrompt,
        n: form.count,
        size: form.size,
        sub2api_output_scale: form.outputScale,
        response_format: 'b64_json'
      })

      const normalized = response.data
        .map((item, index) => normalizeGeneratedImage(item, index, lastResultBaseUrl.value))
        .filter((item): item is GeneratedImageCard => item !== null)

      if (normalized.length === 0) {
        throw new Error(t('imageStudio.emptyResponse'))
      }

      generatedImages.value = normalized
      activeImageId.value = generatedImages.value[0]?.id || null
      pushHistory()
      appStore.showSuccess(t('imageStudio.generateSuccess'))
      return
    }

    if (!selectedKey.value) {
      throw new Error(t('imageStudio.selectKeyFirst'))
    }

    const response = await generateImagesWithApiKey(selectedKey.value.key, {
      model: form.model,
      prompt: requestPrompt,
      n: form.count,
      size: form.size,
      sub2api_output_scale: form.outputScale,
      response_format: 'b64_json'
    })

    lastResultBaseUrl.value = resolveImageResultBaseURL()
    const normalized = response.data
      .map((item, index) => normalizeGeneratedImage(item, index, lastResultBaseUrl.value))
      .filter((item): item is GeneratedImageCard => item !== null)

    if (normalized.length === 0) {
      throw new Error(t('imageStudio.emptyResponse'))
    }

    generatedImages.value = normalized
    activeImageId.value = normalized[0]?.id || null
    pushHistory()
    appStore.showSuccess(t('imageStudio.generateSuccess'))
  } catch (error) {
    console.error('Image generation failed', error)
    errorMessage.value = error instanceof Error ? error.message : t('imageStudio.generateFailed')
  } finally {
    generating.value = false
  }
}

function normalizeGeneratedImage(
  item: { b64_json?: string; url?: string; revised_prompt?: string; file_id?: string },
  index: number,
  baseUrl: string
): GeneratedImageCard | null {
  const imageID = `${Date.now()}-${index}`
  const meta = `${form.model} · ${selectedAspect.value.ratio} · ${form.size}`

  if (item.b64_json) {
    return {
      id: imageID,
      displayUrl: `data:image/png;base64,${item.b64_json}`,
      alt: `generated-image-${index + 1}`,
      revisedPrompt: item.revised_prompt,
      originLabel: t('imageStudio.inlineResult'),
      meta
    }
  }

  if (item.url) {
    const resolvedURL = normalizeResultImageURL(item.url, baseUrl)
    return {
      id: imageID,
      displayUrl: resolvedURL,
      rawUrl: resolvedURL,
      alt: `generated-image-${index + 1}`,
      revisedPrompt: item.revised_prompt,
      originLabel: t('imageStudio.proxyResult'),
      meta
    }
  }

  return null
}

function resolveEndpointForStudioMode(endpoint: string, mode: 'text' | 'image'): string {
  const trimmed = endpoint.trim()
  const fallback = mode === 'image' ? '/v1/images/edits' : '/v1/images/generations'
  if (!trimmed) return fallback

  const normalizedV1 = trimmed.replace(/\/v1\/images\/(generations|edits)\b/i, fallback)
  if (normalizedV1 !== trimmed) {
    return normalizedV1
  }

  return trimmed.replace(/\/images\/(generations|edits)\b/i, fallback.replace(/^\/v1/, ''))
}

function resolveImageResultBaseURL(endpoint?: string): string {
  const trimmed = endpoint?.trim() || ''
  if (trimmed) {
    try {
      return new URL(trimmed, window.location.origin).origin
    } catch {
      // Fall through to the dev/backend defaults below.
    }
  }

  if (import.meta.env.DEV) {
    const devBackend = String(import.meta.env.VITE_DEV_PROXY_TARGET || '').trim()
    if (devBackend) {
      try {
        return new URL(devBackend).origin
      } catch {
        // Ignore malformed dev override and fall back to current origin.
      }
    }
  }

  return window.location.origin
}

function resolveDevBackendOrigin(): string {
  if (!import.meta.env.DEV) {
    return window.location.origin
  }

  const devBackend = String(import.meta.env.VITE_DEV_PROXY_TARGET || '').trim()
  if (!devBackend) {
    return window.location.origin
  }

  try {
    return new URL(devBackend).origin
  } catch {
    return window.location.origin
  }
}

function normalizeResultImageURL(url: string, baseUrl: string): string {
  const resolved = new URL(url, baseUrl || window.location.origin)
  return rewriteDevImageURL(resolved.toString())
}

function rewriteDevImageURL(url: string): string {
  if (!import.meta.env.DEV) {
    return url
  }

  try {
    const parsed = new URL(url, window.location.origin)
    if (!parsed.pathname.startsWith('/p/img/')) {
      return parsed.toString()
    }

    const currentOrigin = window.location.origin
    const devBackendOrigin = resolveDevBackendOrigin()
    if (parsed.origin === currentOrigin && devBackendOrigin !== currentOrigin) {
      parsed.protocol = new URL(devBackendOrigin).protocol
      parsed.host = new URL(devBackendOrigin).host
    }
    return parsed.toString()
  } catch {
    return url
  }
}

function pushHistory() {
  const images = generatedImages.value
    .map((image, index) => toHistoryImageAsset(image, index))
    .filter((image): image is HistoryImageAsset => image !== null)
  const thumbnail = images[0]?.displayUrl || sanitizePersistedImageURL(generatedImages.value[0]?.displayUrl) || ''
  const item: HistoryItem = {
    id: `history-${Date.now()}`,
    mode: studioMode.value,
    prompt: form.prompt.trim(),
    model: form.model,
  size: form.size,
    outputScale: form.outputScale,
    count: form.count,
    aspectId: selectedAspect.value.id,
    aspectLabel: selectedAspect.value.ratio,
    referenceCount: studioMode.value === 'image' ? referenceImages.value.length : 0,
    createdAt: new Date().toISOString(),
    keyName: selectedKey.value?.name || t('imageStudio.previewDirectHistoryLabel'),
    imageCount: generatedImages.value.length,
    thumbnail,
    images
  }
  historyItems.value = [item, ...historyItems.value].slice(0, 8)
  persistHistory()
}

function persistHistory() {
  if (previewMode.value) return
  localStorage.setItem(historyStorageKey.value, JSON.stringify(historyItems.value))
}

function loadHistory() {
  if (previewMode.value) return
  try {
    const raw = localStorage.getItem(historyStorageKey.value)
    if (!raw) return
    const parsed = JSON.parse(raw) as HistoryItem[]
    historyItems.value = Array.isArray(parsed)
      ? parsed.slice(0, 8).map((item) => normalizeHistoryItem(item))
      : []
  } catch {
    historyItems.value = []
  }
}

function clearHistory() {
  historyItems.value = []
  if (!previewMode.value) {
    localStorage.removeItem(historyStorageKey.value)
  }
}

function removeHistoryItem(id: string) {
  historyItems.value = historyItems.value.filter((item) => item.id !== id)
  persistHistory()
}

function restoreHistory(item: HistoryItem) {
  studioMode.value = item.mode === 'image' ? 'image' : 'text'
  form.prompt = item.prompt
  form.model = item.model
  form.size = item.size
  form.outputScale = item.outputScale || 'original'
  form.count = item.count || 1
  selectedAspectId.value = item.aspectId || 'square'
}

function normalizeHistoryItem(item: HistoryItem): HistoryItem {
  const images = Array.isArray(item.images)
    ? item.images
        .map((image) => ({
          ...image,
          displayUrl: rewriteDevImageURL(image.displayUrl),
          rawUrl: image.rawUrl ? rewriteDevImageURL(image.rawUrl) : image.rawUrl
        }))
        .filter((image) => Boolean(image.displayUrl))
    : []

  const fallbackThumbnail = item.thumbnail ? rewriteDevImageURL(item.thumbnail) : images[0]?.displayUrl

  return {
    ...item,
    mode: item.mode === 'image' ? 'image' : 'text',
    referenceCount: item.referenceCount || 0,
    imageCount:
      typeof item.imageCount === 'number' && item.imageCount > 0
        ? item.imageCount
        : Math.max(item.count || 1, images.length || (fallbackThumbnail ? 1 : 0)),
    thumbnail: fallbackThumbnail,
    images
  }
}

function setActiveImage(id: string) {
  activeImageId.value = id
}

function loadRandomPrompt() {
  const ideas = promptIdeas.value
  const selected = ideas[Math.floor(Math.random() * ideas.length)]
  form.prompt = selected
}

function openLightbox(image: GeneratedImageCard) {
  lightboxImage.value = image
}

function openHistoryPreview(item: HistoryItem) {
  const image = getPrimaryHistoryImage(item)
  if (!image) {
    appStore.showError(t('imageStudio.historyPreviewUnavailable'))
    return
  }
  lightboxImage.value = image
}

function markImageLoadFailed(id: string) {
  generatedImages.value = generatedImages.value.map((image) => {
    if (image.id !== id) return image

    const rewrittenURL = rewriteDevImageURL(image.displayUrl)
    if (rewrittenURL !== image.displayUrl) {
      return {
        ...image,
        displayUrl: rewrittenURL,
        rawUrl: image.rawUrl ? rewriteDevImageURL(image.rawUrl) : image.rawUrl,
        loadFailed: false
      }
    }

    return { ...image, loadFailed: true }
  })
}

function downloadImage(image: GeneratedImageCard) {
  void downloadImageAsset(image, image.revisedPrompt || form.prompt)
}

function downloadHistoryImage(item: HistoryItem) {
  const image = getPrimaryHistoryImage(item)
  if (!image) {
    appStore.showError(t('imageStudio.historyDownloadUnavailable'))
    return
  }
  void downloadImageAsset(image, item.prompt)
}

function getPrimaryHistoryImage(item: HistoryItem): GeneratedImageCard | null {
  const source = item.images?.[0]
  if (!source?.displayUrl) {
    return null
  }

  return {
    id: source.id || `${item.id}-history`,
    displayUrl: source.displayUrl,
    rawUrl: source.rawUrl,
    alt: source.alt || `${item.id}-history-image`,
    revisedPrompt: source.revisedPrompt || item.prompt,
    originLabel: source.originLabel || t('imageStudio.proxyResult'),
    meta: source.meta || `${item.model} · ${item.aspectLabel} · ${item.size}`
  }
}

function toHistoryImageAsset(image: GeneratedImageCard, index: number): HistoryImageAsset | null {
  const displayUrl = sanitizePersistedImageURL(image.displayUrl)
  if (!displayUrl) {
    return null
  }

  return {
    id: `${image.id}-history-${index}`,
    displayUrl,
    rawUrl: sanitizePersistedImageURL(image.rawUrl),
    alt: image.alt,
    revisedPrompt: image.revisedPrompt,
    originLabel: image.originLabel,
    meta: image.meta
  }
}

function sanitizePersistedImageURL(url?: string): string | undefined {
  if (!url) return undefined
  const normalized = rewriteDevImageURL(url)
  if (normalized.startsWith('data:') && normalized.length > maxPersistedImageURLLength) {
    return undefined
  }
  return normalized
}

function resolveDownloadSourceURL(url: string): string {
  if (!url || url.startsWith('data:')) {
    return url
  }

  try {
    const parsed = new URL(url, window.location.origin)
    if (parsed.protocol.startsWith('http') && parsed.hostname.toLowerCase() === 'image.loucer.cn') {
      return `/direct-image-loucer${parsed.pathname}${parsed.search}`
    }
    return parsed.toString()
  } catch {
    return url
  }
}

async function downloadImageAsset(image: GeneratedImageCard, prompt: string) {
  const filename = `${slugify(image.revisedPrompt || prompt || 'sub2api-image')}.png`
  const source = resolveDownloadSourceURL(image.rawUrl || image.displayUrl)

  if (!source) {
    appStore.showError(t('imageStudio.downloadFailed'))
    return
  }

  if (source.startsWith('data:')) {
    triggerDownload(source, filename)
    return
  }

  try {
    const response = await fetch(source)
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`)
    }
    const blob = await response.blob()
    const objectURL = URL.createObjectURL(blob)
    triggerDownload(objectURL, filename)
    setTimeout(() => URL.revokeObjectURL(objectURL), 1000)
  } catch (error) {
    console.error('Image download failed', error)
    window.open(image.rawUrl || image.displayUrl, '_blank', 'noopener,noreferrer')
    appStore.showError(t('imageStudio.downloadFallbackOpened'))
  }
}

function triggerDownload(href: string, filename: string) {
  const link = document.createElement('a')
  link.href = href
  link.download = filename
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

async function copyPrompt(prompt: string) {
  try {
    await navigator.clipboard.writeText(prompt)
    appStore.showSuccess(t('imageStudio.copyPromptSuccess'))
  } catch {
    appStore.showError(t('imageStudio.copyPromptFailed'))
  }
}

function slugify(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9\u4e00-\u9fa5]+/gi, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 36) || 'sub2api-image'
}

function maskKey(value: string): string {
  if (value.length <= 12) return value
  return `${value.slice(0, 6)}...${value.slice(-4)}`
}

function formatRelativeTime(value: string): string {
  const date = new Date(value)
  const diff = Date.now() - date.getTime()
  const minute = 60 * 1000
  const hour = 60 * minute
  if (diff < hour) return t('imageStudio.minutesAgo', { count: Math.max(1, Math.floor(diff / minute)) })
  if (diff < 24 * hour) return t('imageStudio.hoursAgo', { count: Math.max(1, Math.floor(diff / hour)) })
  return locale.value.startsWith('zh')
    ? `${date.getMonth() + 1}/${date.getDate()}`
    : `${date.toLocaleDateString()}`
}
</script>

<style scoped>
.image-studio-slider {
  width: 100%;
  appearance: none;
  height: 6px;
  border-radius: 9999px;
  background: linear-gradient(90deg, rgba(59, 130, 246, 0.9), rgba(148, 163, 184, 0.35));
  outline: none;
}

.image-studio-slider::-webkit-slider-thumb {
  appearance: none;
  width: 20px;
  height: 20px;
  border-radius: 9999px;
  background: #ffffff;
  border: 3px solid rgb(59 130 246);
  box-shadow: 0 6px 16px rgba(59, 130, 246, 0.28);
  cursor: pointer;
}

.image-studio-slider::-moz-range-thumb {
  width: 20px;
  height: 20px;
  border-radius: 9999px;
  background: #ffffff;
  border: 3px solid rgb(59 130 246);
  box-shadow: 0 6px 16px rgba(59, 130, 246, 0.28);
  cursor: pointer;
}

.image-stage-grid {
  background-image:
    linear-gradient(rgba(255, 255, 255, 0.04) 1px, transparent 1px),
    linear-gradient(90deg, rgba(255, 255, 255, 0.04) 1px, transparent 1px);
  background-size: 28px 28px;
}

.mask-brush-slider {
  width: 92px;
  appearance: none;
  height: 4px;
  border-radius: 9999px;
  background: linear-gradient(90deg, rgba(20, 184, 166, 0.95), rgba(148, 163, 184, 0.3));
  outline: none;
}

.mask-brush-slider::-webkit-slider-thumb {
  appearance: none;
  width: 14px;
  height: 14px;
  border-radius: 9999px;
  background: #ffffff;
  border: 2px solid rgb(20 184 166);
  cursor: pointer;
}

.mask-brush-slider::-moz-range-thumb {
  width: 14px;
  height: 14px;
  border-radius: 9999px;
  background: #ffffff;
  border: 2px solid rgb(20 184 166);
  cursor: pointer;
}
</style>

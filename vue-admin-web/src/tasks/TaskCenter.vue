<script setup lang="ts">
import { computed, shallowRef, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { locale } from '@/i18n'
import { useAuthStore } from '@/stores/modules/auth'
import {
  TaskModel,
  configure,
  filters,
  options,
  intervals,
  period,
  resources,
  verb,
  type Row,
} from './model'
import { risk } from './labels'
import { view } from './view'
import './style.css'

const route = useRoute(),
  router = useRouter(),
  auth = useAuthStore()
const res = computed(() => resources[route.path.split('/').pop() || 'overview'] || 'overview')
const zh = computed(() => locale.value === 'zh-CN')
const model = computed(() => {
  const perms = auth.permissions
  return new TaskModel(res.value, (k) => perms.includes('*:*:*') || perms.includes('task:' + k))
})
const s = shallowRef(model.value.state)
watchEffect((cleanup) => {
  const m = model.value
  const sync = () => {
    s.value = m.snapshot()
  }
  sync()
  const unsubscribe = m.subscribe(sync),
    stop = m.start()
  cleanup(() => {
    unsubscribe()
    stop()
  })
})
const data = computed(() => s.value.data),
  d = computed(() => s.value.drawer),
  f = computed(() => s.value.draft)
const v = computed(() =>
  view(model.value, s.value, zh.value, (r, q) => {
    configure(r, q)
    void router.push('/tasks/' + (r === 'jobs' ? 'async' : r))
  }),
)
const t = (k: string) => v.value.t(k)
const notice = computed(() =>
  s.value.notice.startsWith('act_') ? t('notice') + ' · ' + s.value.notice : t(s.value.notice),
)
const input = (e: Event) => (e.target as HTMLInputElement).value
const checked = (e: Event) => (e.target as HTMLInputElement).checked
function extraPage(n: number) {
  const x = d.value
  if (x) void model.value.open(x.res, x.id, x.tab, n)
}
function tab(k: string) {
  const x = d.value
  if (x) void model.value.open(x.res, x.id, k)
}
function open(r: Row) {
  v.value.main(r)[0]?.run()
}
</script>
<template>
  <section class="tasks">
    <header class="bar">
      <h2>{{ v.title(res) }}</h2>
      <div class="tools">
        <span class="hint">{{ v.val(data, 'as_of') }}</span>
        <select
          v-if="res === 'overview'"
          :aria-label="t('window')"
          :value="s.filters.window"
          @change="model.load(1, { window: input($event) })"
        >
          <option v-for="x in period" :key="x">{{ x }}</option>
        </select>
        <template v-if="intervals[res]"
          ><el-switch :model-value="s.auto" @change="model.update({ auto: !!$event })" />{{
            t('auto')
          }}
          · {{ intervals[res] }}s</template
        >
        <el-button :loading="s.loading" @click="model.load()">{{ t('refresh') }}</el-button>
      </div>
    </header>
    <p v-if="s.error" class="warn" role="alert">{{ t(s.error) }}</p>
    <p v-if="notice" class="note">{{ notice }}</p>
    <div v-if="s.pending" class="note">
      {{ t('uncertain') }}
      <el-button :disabled="s.busy" @click="model.send(true)">{{ t('recover') }}</el-button
      ><el-button v-if="s.unresolved" @click="model.send(false)">{{ t('resend') }}</el-button>
    </div>
    <template v-if="res === 'overview'">
      <p v-if="!data.as_of && s.loading">{{ t('loading') }}</p>
      <template v-if="data.queue">
        <h3>{{ t('queue') }}</h3>
        <div class="tiles">
          <button v-for="x in v.stats('queue')" :key="x.name" class="tile" @click="v.drill(x.name)">
            {{ t(x.name) }}<strong>{{ x.n }}</strong>
          </button>
        </div>
        <div class="block">
          <div class="bar">
            <h3>{{ t('trend') }}</h3>
            {{ t('success_rate') }} · {{ v.rate }}
          </div>
          <div class="chart">
            <i
              v-for="(x, i) in v.trend"
              :key="i"
              :title="x.caption"
              :style="{ height: x.height + '%' }"
            />
          </div>
          <div class="bar hint">
            <span>{{ v.val(data, 'from') }}</span
            ><span>{{ v.val(data, 'as_of') }}</span>
          </div>
          <div class="tools">
            <button
              v-for="x in v.stats('totals')"
              :key="x.name"
              class="link"
              :class="v.color(x.name)"
              @click="v.drill(x.name)"
            >
              {{ t(x.name) }} · {{ x.n }}
            </button>
          </div>
        </div></template
      >
      <div class="duo">
        <div v-for="x in v.ranks" :key="x.k" class="block">
          <h3>{{ t(x.k === 'executions' ? 'volume' : 'failures') }}</h3>
          <span v-if="!x.rows.length">{{ t('none') }}</span
          ><button
            v-for="r in x.rows"
            :key="String(r.kind)"
            class="link rank"
            @click="v.drill(x.k === 'executions' ? x.k : 'failed', String(r.kind))"
          >
            {{ r.kind }}<progress :max="x.max" :value="Number(r.n)" />{{ r.n }}
          </button>
        </div>
      </div>
      <div class="duo">
        <div class="block">
          <h3>{{ t('attention') }}</h3>
          <button v-for="x in v.attention" :key="x.name" class="link rank" @click="v.drill(x.name)">
            {{ t(x.name) }}<b>{{ x.n }}</b>
          </button>
        </div>
        <div class="block">
          <h3>{{ t('health') }}</h3>
          <template v-for="k in ['workers', 'schedules']" :key="k"
            ><p v-if="data[k]">{{ t(k) }} · {{ v.val(data, k) }}</p></template
          >
        </div>
      </div>
    </template>
    <div v-else class="block">
      <form v-if="filters[res]" class="filters" @submit.prevent="model.load(1)">
        <label v-for="k in filters[res].split(' ')" :key="k"
          >{{ t(k)
          }}<el-select
            v-if="options(res, k, zh).length"
            :aria-label="t(k)"
            style="width: 165px"
            clearable
            collapse-tags
            :placeholder="t('all')"
            :multiple="res === 'jobs' && k === 'status'"
            :model-value="
              res === 'jobs' && k === 'status'
                ? s.filters[k]?.split(',').filter(Boolean) || []
                : s.filters[k] || undefined
            "
            @change="model.set(k, Array.isArray($event) ? $event.join(',') : $event || '')"
          >
            <el-option
              v-for="opt in options(res, k, zh)"
              :key="opt.value"
              :value="opt.value"
              :label="opt.label"
            /> </el-select
          ><input
            v-else
            :placeholder="['from', 'to'].includes(k) ? 'ISO 8601' : t(k)"
            :value="s.filters[k] || ''"
            @input="model.set(k, input($event))"
        /></label>
        <el-button type="primary" native-type="submit">{{ t('search') }}</el-button
        ><el-button @click="model.load(1, {})">{{ t('clear') }}</el-button>
      </form>
      <div class="scroll">
        <table>
          <thead>
            <tr>
              <th v-for="k in v.cols(res)" :key="k">{{ t(k) }}</th>
              <th>{{ t('open') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(r, i) in v.entries" :key="i" @dblclick="open(r)">
              <td v-for="k in v.cols(res)" :key="k" :title="v.val(r, k)">
                <span
                  :class="
                    ['status', 'display', 'outcome'].includes(k) ? 'tag ' + v.color(r[k]) : ''
                  "
                  >{{ v.val(r, k) }}</span
                >
              </td>
              <td>
                <button v-for="x in v.main(r)" :key="x.text" class="link" @click="x.run">
                  {{ x.text }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="!v.entries.length">{{ t(s.loading ? 'loading' : 'none') }}</p>
      </div>
      <div v-if="res !== 'limits'" class="pager">
        {{ t('total') }} {{ data.total || 0
        }}<el-button size="small" :disabled="s.page <= 1" @click="model.load(s.page - 1)">{{
          t('previous')
        }}</el-button
        >{{ s.page
        }}<el-button
          size="small"
          :disabled="s.page * 20 >= Number(data.total || 0)"
          @click="model.load(s.page + 1)"
          >{{ t('next') }}</el-button
        >
      </div>
    </div>
    <el-drawer
      :model-value="!!d"
      :title="d && v.title(d.res)"
      size="min(800px, 100vw)"
      @close="model.close()"
    >
      <section v-if="d" class="tasks">
        <p v-if="s.error" class="warn">{{ t(s.error) }}</p>
        <p v-if="notice" class="note">{{ notice }}</p>
        <div class="tabs">
          <button
            v-for="k in model.tabs(d)"
            :key="k"
            class="link"
            :aria-selected="d.tab === k"
            @click="tab(k)"
          >
            {{ v.title(k) }}
          </button>
        </div>
        <p v-if="v.target.matching_workers === 0" class="warn">{{ t('no_match') }}</p>
        <dl>
          <template v-for="x in v.extra" :key="x.key"
            ><dt>{{ x.title }}</dt>
            <dd>{{ x.value }}</dd></template
          >
        </dl>
        <div v-if="v.extra.length" class="tools">
          <el-button
            v-for="x in v.ops(v.target)"
            :key="x.op"
            :disabled="v.disabled"
            :type="x.op === 'cancel' ? 'danger' : 'default'"
            @click="model.prepare(x.op, v.target)"
            >{{ x.text }}</el-button
          >
        </div>
        <div v-if="v.section !== 'details'" class="scroll">
          <table>
            <thead>
              <tr>
                <th v-for="k in v.cols(v.section)" :key="k">{{ t(k) }}</th>
                <th>{{ t('open') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(r, i) in v.sub" :key="i">
                <td v-for="k in v.cols(v.section)" :key="k" :title="v.val(r, k)">
                  {{ v.val(r, k) }}
                </td>
                <td>
                  <button
                    v-for="x in v.links(r, v.section)"
                    :key="x.text"
                    class="link"
                    @click="x.run"
                  >
                    {{ x.text }}
                  </button>
                  <el-button
                    v-for="x in v.ops(r)"
                    :key="x.op"
                    size="small"
                    :disabled="v.disabled"
                    @click="model.prepare(x.op, r)"
                    >{{ x.text }}</el-button
                  >
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="!v.sub.length">{{ t('none') }}</p>
        </div>
        <div v-if="d.extra.total != null" class="pager">
          {{ t('total') }} {{ d.extra.total
          }}<el-button size="small" :disabled="d.page <= 1" @click="extraPage(d.page - 1)">{{
            t('previous')
          }}</el-button
          >{{ d.page
          }}<el-button
            size="small"
            :disabled="d.page * 20 >= Number(d.extra.total)"
            @click="extraPage(d.page + 1)"
            >{{ t('next') }}</el-button
          >
        </div>
        <el-button v-if="s.pending" @click="model.send(true)">{{ t('recover') }}</el-button>
      </section></el-drawer
    >
    <el-dialog
      :model-value="!!f"
      width="min(500px,95vw)"
      :title="f && t(verb(f.op, f.row))"
      append-to-body
      @close="model.update({ draft: undefined })"
    >
      <section v-if="f" class="tasks">
        <p v-if="notice" class="note">{{ notice }}</p>
        <p class="warn">{{ risk(f.op, zh) }}</p>
        <dl>
          <template v-for="x in v.preview" :key="x.key"
            ><dt>{{ x.title }}</dt>
            <dd>{{ x.value }}</dd></template
          >
        </dl>
        <div v-if="f.op === 'limit'" class="tools">
          <template v-if="f.row.kind !== ''">
            <label
              ><input
                type="checkbox"
                :checked="f.paused"
                :disabled="f.confirm"
                @change="model.edit({ paused: checked($event) })"
              />{{ t('paused') }}</label
            >
            <label
              ><input
                type="checkbox"
                :checked="f.inherit"
                :disabled="f.confirm"
                @change="model.edit({ inherit: checked($event) })"
              />{{ t('inherit') }}</label
            ></template
          >
          <label v-if="!f.inherit"
            >{{ t('new_value') }}
            <input
              type="number"
              min="1"
              max="10000"
              :value="f.capacity"
              :disabled="f.confirm"
              @input="model.edit({ capacity: Number(input($event)) })"
          /></label>
        </div>
        <label
          >{{ t('required')
          }}<textarea
            maxlength="200"
            rows="3"
            :readonly="f.confirm"
            :value="f.reason"
            @input="model.edit({ reason: input($event) })"
          />
        </label>
        <p v-if="f.confirm">
          {{ t('approval')
          }}<button class="link" @click="model.edit({ confirm: false })">{{ t('back') }}</button>
        </p>
      </section>
      <template #footer
        ><el-button @click="model.update({ draft: undefined })">{{ t('close') }}</el-button
        ><el-button
          type="primary"
          :loading="s.busy"
          :disabled="v.disabled || !f?.reason.trim()"
          @click="model.submit()"
          >{{ t(f?.confirm ? 'confirm' : 'apply') }}</el-button
        ></template
      >
    </el-dialog>
  </section>
</template>

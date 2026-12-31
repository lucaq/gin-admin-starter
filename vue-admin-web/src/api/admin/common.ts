import { apiRequest } from '@/utils/request'

export interface BackendPage<T> {
  items: T[]
  total: number
  page: number
  page_size?: number
  pageSize?: number
}

export interface ChangeResult<T> {
  value: T
  projectionRebuildNeeded: boolean
}

export async function loadEveryPage<T>(
  path: string,
  params: Record<string, string | number | boolean> = {},
) {
  const result: T[] = []
  let page = 1
  while (true) {
    const response = await apiRequest<BackendPage<T>>({
      method: 'GET',
      url: path,
      params: { ...params, page, page_size: 100 },
    })
    result.push(...response.items)
    if (result.length >= response.total || response.items.length === 0) return result
    page += 1
  }
}

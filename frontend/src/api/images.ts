export interface ImageGenerationRequest {
  model: string
  prompt: string
  n?: number
  size?: string
  response_format?: 'b64_json' | 'url'
  sub2api_output_scale?: 'original' | '2k' | '4k'
}

export interface ImageEditRequest {
  model: string
  prompt: string
  images: File[]
  mask?: File | null
  n?: number
  size?: string
  response_format?: 'b64_json' | 'url'
  sub2api_output_scale?: 'original' | '2k' | '4k'
}

export interface ImageGenerationResponseItem {
  b64_json?: string
  url?: string
  revised_prompt?: string
  file_id?: string
}

export interface ImageGenerationResponse {
  created?: number
  task_id?: string
  data: ImageGenerationResponseItem[]
}

export interface ImageGenerationError extends Error {
  status?: number
  payload?: unknown
}

function buildImageGenerationError(status: number, payload: unknown, fallback: string): ImageGenerationError {
  const error = new Error(fallback) as ImageGenerationError
  error.status = status
  error.payload = payload
  return error
}

export async function generateImagesWithApiKey(
  apiKey: string,
  payload: ImageGenerationRequest,
  signal?: AbortSignal
): Promise<ImageGenerationResponse> {
  return requestImageGeneration('/v1/images/generations', {
    Authorization: `Bearer ${apiKey}`,
    'Content-Type': 'application/json',
    Accept: 'application/json'
  }, payload, signal)
}

export async function generateImagesWithDirectEndpoint(
  endpoint: string,
  apiKey: string,
  payload: ImageGenerationRequest,
  signal?: AbortSignal
): Promise<ImageGenerationResponse> {
  return requestImageGeneration(resolveDirectEndpointForBrowser(endpoint), {
    Authorization: `Bearer ${apiKey}`,
    'Content-Type': 'application/json',
    Accept: 'application/json'
  }, payload, signal)
}

export async function generateImageEditsWithApiKey(
  apiKey: string,
  payload: ImageEditRequest,
  signal?: AbortSignal
): Promise<ImageGenerationResponse> {
  return requestImageEdit('/v1/images/edits', {
    Authorization: `Bearer ${apiKey}`,
    Accept: 'application/json'
  }, payload, signal)
}

export async function generateImageEditsWithDirectEndpoint(
  endpoint: string,
  apiKey: string,
  payload: ImageEditRequest,
  signal?: AbortSignal
): Promise<ImageGenerationResponse> {
  return requestImageEdit(resolveDirectEndpointForBrowser(endpoint), {
    Authorization: `Bearer ${apiKey}`,
    Accept: 'application/json'
  }, payload, signal)
}

function resolveDirectEndpointForBrowser(endpoint: string): string {
  const trimmed = endpoint.trim()
  if (/^https:\/\/image\.loucer\.cn\//i.test(trimmed)) {
    return trimmed.replace(/^https:\/\/image\.loucer\.cn/i, '/direct-image-loucer')
  }
  return trimmed
}

async function requestImageGeneration(
  url: string,
  headers: Record<string, string>,
  payload: unknown,
  signal?: AbortSignal
): Promise<ImageGenerationResponse> {
  const response = await fetch(url, {
    method: 'POST',
    headers,
    body: JSON.stringify(payload),
    signal
  })

  const rawText = await response.text()
  let parsed: unknown = null
  try {
    parsed = rawText ? JSON.parse(rawText) : null
  } catch {
    parsed = rawText
  }

  if (!response.ok) {
    const message =
      typeof parsed === 'object' && parsed && 'error' in parsed
        ? String((parsed as { error?: { message?: string } }).error?.message || fallbackErrorMessage(response.status))
        : typeof parsed === 'string' && parsed.trim() !== ''
          ? parsed
          : fallbackErrorMessage(response.status)
    throw buildImageGenerationError(response.status, parsed, message)
  }

  if (!parsed || typeof parsed !== 'object' || !('data' in parsed)) {
    throw buildImageGenerationError(response.status, parsed, '图片接口返回了无法识别的数据')
  }

  return parsed as ImageGenerationResponse
}

async function requestImageEdit(
  url: string,
  headers: Record<string, string>,
  payload: ImageEditRequest,
  signal?: AbortSignal
): Promise<ImageGenerationResponse> {
  const formData = new FormData()
  formData.append('model', payload.model)
  formData.append('prompt', payload.prompt)
  if (payload.n) formData.append('n', String(payload.n))
  if (payload.size) formData.append('size', payload.size)
  if (payload.response_format) formData.append('response_format', payload.response_format)
  if (payload.sub2api_output_scale && payload.sub2api_output_scale !== 'original') {
    formData.append('sub2api_output_scale', payload.sub2api_output_scale)
  }
  payload.images.forEach((file, index) => {
    formData.append(index === 0 ? 'image' : 'image[]', file, file.name)
  })
  if (payload.mask) {
    formData.append('mask', payload.mask, payload.mask.name)
  }

  const response = await fetch(url, {
    method: 'POST',
    headers,
    body: formData,
    signal
  })

  const rawText = await response.text()
  let parsed: unknown = null
  try {
    parsed = rawText ? JSON.parse(rawText) : null
  } catch {
    parsed = rawText
  }

  if (!response.ok) {
    const message =
      typeof parsed === 'object' && parsed && 'error' in parsed
        ? String((parsed as { error?: { message?: string } }).error?.message || fallbackEditErrorMessage(response.status))
        : typeof parsed === 'string' && parsed.trim() !== ''
          ? parsed
          : fallbackEditErrorMessage(response.status)
    throw buildImageGenerationError(response.status, parsed, message)
  }

  if (!parsed || typeof parsed !== 'object' || !('data' in parsed)) {
    throw buildImageGenerationError(response.status, parsed, '图生图接口返回了无法识别的数据')
  }

  return parsed as ImageGenerationResponse
}

function fallbackErrorMessage(status: number): string {
  if (status === 401) return '这把 API Key 没有权限调用图片接口'
  if (status === 403) return '图片请求被上游拒绝，请检查分组或上游账号状态'
  if (status === 429) return '当前图片请求过于频繁，请稍后再试'
  if (status >= 500) return '图片服务暂时不可用，请稍后重试'
  return `图片接口请求失败（${status}）`
}

function fallbackEditErrorMessage(status: number): string {
  if (status === 400) return '图生图请求格式不对，请检查参考图和参数'
  if (status === 401) return '这把 API Key 没有权限调用图生图接口'
  if (status === 403) return '图生图请求被上游拒绝，请检查分组或上游账号状态'
  if (status === 413) return '上传的参考图太大了，请压缩后再试'
  if (status === 429) return '当前图生图请求过于频繁，请稍后再试'
  if (status >= 500) return '图生图服务暂时不可用，请稍后重试'
  return `图生图接口请求失败（${status}）`
}

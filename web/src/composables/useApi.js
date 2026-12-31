const BASE_URL = import.meta.env.VITE_API_URL || ''

export async function api(path, options = {}) {
    let reqPath = path
    let reqOptions = { ...options }
    if (reqPath.startsWith('/api/v1/supervisor/')) {
        let wbId = null
        try { wbId = localStorage.getItem('hris:supervisor:work_base_id') } catch {}
        if (wbId) {
            if (reqOptions.body instanceof FormData) {
                if (!reqOptions.body.has('work_base_id')) reqOptions.body.append('work_base_id', wbId)
            } else if (typeof reqOptions.body === 'string' && reqOptions.body.trim().startsWith('{')) {
                try {
                    const parsed = JSON.parse(reqOptions.body)
                    if (parsed && typeof parsed === 'object' && parsed.work_base_id === undefined) {
                        parsed.work_base_id = Number(wbId)
                        reqOptions.body = JSON.stringify(parsed)
                    }
                } catch {}
            } else {
                reqPath += (reqPath.includes('?') ? '&' : '?') + 'work_base_id=' + encodeURIComponent(wbId)
            }
        }
    }
    const reqMethod = (reqOptions.method || 'GET').toUpperCase()
    if (window.location.pathname.startsWith('/supervisor') && reqPath.startsWith('/api/v1/') &&
        !reqPath.startsWith('/api/v1/supervisor/') && !['GET', 'HEAD', 'OPTIONS'].includes(reqMethod)) {
        throw new Error('Aksi tulis hanya tersedia di dashboard Core.')
    }
    const url = `${BASE_URL}${reqPath}`
    options = reqOptions

    const defaultHeaders = {
        'Accept': 'application/json',
        'Content-Type': 'application/json',
    }

    const token = localStorage.getItem('token')
    if (token) {
        defaultHeaders['Authorization'] = `Bearer ${token}`
    }

    const mergedHeaders = { ...defaultHeaders, ...(options.headers || {}) }

    if (options.body instanceof FormData) {
        delete mergedHeaders['Content-Type'];
    }

    const fetchOptions = {
        ...options,
        headers: mergedHeaders,
    }

    const response = await fetch(url, fetchOptions)

    // Token kedaluwarsa / dicabut → bersihkan sesi dan kembali ke login
    // (dokumen 02 §4.3 & A8), bukan menampilkan error mentah.
    if (response.status === 401) {
        localStorage.removeItem('token')
        if (!window.location.pathname.startsWith('/login')) {
            window.location.assign('/login?expired=1')
        }
    }

    if (!response.ok) {
        let message = `API error: ${response.status}`
        let responseData = null
        try {
            responseData = await response.json()
            if (responseData.message) {
                message = responseData.message
            } else if (responseData.errors) {
                const first = Object.values(responseData.errors).flat()
                message = first.length ? first[0] : message
            }
        } catch {}
        
        const error = new Error(message)
        error.response = {
            status: response.status,
            data: responseData
        }
        throw error
    }

    return response.json()
}

export function useApi() {
    const get = (path, options = {}) => api(path, { ...options, method: 'GET' })
    const post = (path, body, options = {}) => api(path, { ...options, method: 'POST', body: body instanceof FormData ? body : JSON.stringify(body) })
    const put = (path, body, options = {}) => api(path, { ...options, method: 'PUT', body: body instanceof FormData ? body : JSON.stringify(body) })
    const patch = (path, body, options = {}) => api(path, { ...options, method: 'PATCH', body: body instanceof FormData ? body : JSON.stringify(body) })
    const destroy = (path, options = {}) => api(path, { ...options, method: 'DELETE' })

    return { get, post, put, patch, destroy, api }
}

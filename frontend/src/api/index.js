import axios from 'axios'

const api = axios.create({
  baseURL: window.location.origin,
  timeout: 10000,
})

api.interceptors.request.use(config => {
  const token = localStorage.getItem('rss_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

api.interceptors.response.use(
  res => res,
  err => {
    if (err.response && err.response.status === 401) {
      localStorage.removeItem('rss_token')
      window.location.hash = '#/login'
    }
    return Promise.reject(err)
  }
)

export default api

import { useEffect, useRef, useCallback, useState } from 'react'
import type { MySQLLiveSnapshot } from "@/shared/types"
import { API_BASE, SSE_RECONNECT_DELAY } from "@/shared/lib/constants"

const MAX_HISTORY = 60 // Keep last 60 snapshots for sparklines (~3 min at 3s interval)

export function useMySQLLive(enabled = true, interval = 3, checkId?: string) {
  const [snapshot, setSnapshot] = useState<MySQLLiveSnapshot | null>(null)
  const [history, setHistory] = useState<MySQLLiveSnapshot[]>([])
  const [connected, setConnected] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const esRef = useRef<EventSource | null>(null)
  const reconnectTimerRef = useRef<number | null>(null)
  const mountedRef = useRef(false)

  const connect = useCallback(() => {
    if (!enabled || !mountedRef.current) return
    if (reconnectTimerRef.current !== null) {
      window.clearTimeout(reconnectTimerRef.current)
      reconnectTimerRef.current = null
    }
    if (esRef.current) esRef.current.close()

    const token = localStorage.getItem('healthops_token')
    let url = `${API_BASE}/mysql/live?interval=${interval}`
    if (checkId) url += `&checkId=${encodeURIComponent(checkId)}`
    if (token) url += `&token=${encodeURIComponent(token)}`

    const es = new EventSource(url)
    esRef.current = es

    es.addEventListener('mysql_live', (event) => {
      if (!mountedRef.current) return
      try {
        const data = JSON.parse(event.data) as MySQLLiveSnapshot
        setSnapshot(data)
        setHistory(prev => {
          const next = [...prev, data]
          return next.length > MAX_HISTORY ? next.slice(-MAX_HISTORY) : next
        })
        setConnected(true)
        setError(null)
      } catch { /* ignore malformed events */ }
    })

    es.addEventListener('error', (event) => {
      if (!mountedRef.current) return
      try {
        const data = JSON.parse((event as MessageEvent).data)
        setError(data.error || 'Connection error')
      } catch {
        setError('Connection lost')
      }
    })

    es.onerror = () => {
      if (!mountedRef.current) return
      setConnected(false)
      es.close()
      reconnectTimerRef.current = window.setTimeout(connect, SSE_RECONNECT_DELAY)
    }
  }, [enabled, interval, checkId])

  useEffect(() => {
    mountedRef.current = true
    if (enabled) {
      connect()
    } else {
      setConnected(false)
    }
    return () => {
      mountedRef.current = false
      if (reconnectTimerRef.current !== null) {
        window.clearTimeout(reconnectTimerRef.current)
        reconnectTimerRef.current = null
      }
      esRef.current?.close()
      esRef.current = null
    }
  }, [connect, enabled])

  return { snapshot, history, connected, error }
}

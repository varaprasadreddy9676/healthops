import { useEffect, useRef, useCallback, useState } from 'react'
import { SSE_RECONNECT_DELAY } from "@/shared/lib/constants"
import type { ServerSnapshot } from "@/shared/types"

export interface ServerLiveState {
  snapshot: ServerSnapshot | null
  history: ServerSnapshot[]
  connected: boolean
}

const MAX_HISTORY = 60

export function useServerLive(serverId: string | undefined, enabled = true): ServerLiveState {
  const [snapshot, setSnapshot] = useState<ServerSnapshot | null>(null)
  const [history, setHistory] = useState<ServerSnapshot[]>([])
  const [connected, setConnected] = useState(false)
  const esRef = useRef<EventSource | null>(null)
  const reconnectTimerRef = useRef<number | null>(null)
  const mountedRef = useRef(false)

  const connect = useCallback(() => {
    if (!serverId || !enabled || !mountedRef.current) return
    if (reconnectTimerRef.current !== null) {
      window.clearTimeout(reconnectTimerRef.current)
      reconnectTimerRef.current = null
    }
    if (esRef.current) esRef.current.close()

    const token = localStorage.getItem('healthops_token')
    const params = new URLSearchParams()
    params.set('interval', '5')
    if (token) params.set('token', token)
    const url = `/api/v1/servers/${encodeURIComponent(serverId)}/live?${params}`
    const es = new EventSource(url)
    esRef.current = es

    es.onopen = () => {
      if (mountedRef.current) setConnected(true)
    }

    es.addEventListener('snapshot', (event) => {
      if (!mountedRef.current) return
      try {
        const snap = JSON.parse((event as MessageEvent).data) as ServerSnapshot
        setSnapshot(snap)
        setHistory(prev => {
          const next = [...prev, snap]
          return next.length > MAX_HISTORY ? next.slice(-MAX_HISTORY) : next
        })
      } catch { /* ignore malformed */ }
    })

    es.onerror = () => {
      if (!mountedRef.current) return
      setConnected(false)
      es.close()
      reconnectTimerRef.current = window.setTimeout(connect, SSE_RECONNECT_DELAY)
    }
  }, [serverId, enabled])

  useEffect(() => {
    mountedRef.current = true
    if (enabled && serverId) {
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
  }, [connect, enabled, serverId])

  return { snapshot: enabled ? snapshot : null, history, connected: enabled && connected }
}

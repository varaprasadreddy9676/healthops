import { useEffect, useRef, useCallback, useState } from 'react'
import type { SSEPayload } from "@/shared/types"
import { SSE_RECONNECT_DELAY } from "@/shared/lib/constants"

export function useSSE(onMessage: (payload: SSEPayload) => void) {
  const [connected, setConnected] = useState(false)
  const esRef = useRef<EventSource | null>(null)
  const reconnectTimerRef = useRef<number | null>(null)
  const mountedRef = useRef(false)
  const onMessageRef = useRef(onMessage)
  onMessageRef.current = onMessage

  const connect = useCallback(() => {
    if (!mountedRef.current) return
    if (reconnectTimerRef.current !== null) {
      window.clearTimeout(reconnectTimerRef.current)
      reconnectTimerRef.current = null
    }
    if (esRef.current) esRef.current.close()

    const token = localStorage.getItem('healthops_token')
    const url = token ? `/api/v1/events?token=${encodeURIComponent(token)}` : '/api/v1/events'
    const es = new EventSource(url)
    esRef.current = es

    es.onopen = () => {
      if (mountedRef.current) setConnected(true)
    }

    // Listen for both named 'snapshot' events and unnamed message events
    const handler = (event: MessageEvent) => {
      if (!mountedRef.current) return
      try {
        const payload = JSON.parse(event.data) as SSEPayload
        onMessageRef.current(payload)
      } catch { /* ignore malformed events */ }
    }

    es.addEventListener('snapshot', handler as EventListener)
    es.onmessage = handler

    es.onerror = () => {
      if (!mountedRef.current) return
      setConnected(false)
      es.close()
      reconnectTimerRef.current = window.setTimeout(connect, SSE_RECONNECT_DELAY)
    }
  }, [])

  useEffect(() => {
    mountedRef.current = true
    connect()
    return () => {
      mountedRef.current = false
      if (reconnectTimerRef.current !== null) {
        window.clearTimeout(reconnectTimerRef.current)
        reconnectTimerRef.current = null
      }
      esRef.current?.close()
      esRef.current = null
    }
  }, [connect])

  return { connected }
}

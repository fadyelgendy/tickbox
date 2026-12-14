// OS notifications when a task is done or an agent finishes. The backend
// shows them (notify-send, macOS Notification Center, Windows toasts), so
// they work whether or not the window is in front; this only remembers
// the user's choice and tells the backend.
import { api } from './api'

export const notifications = $state({ on: localStorage.getItem('tickbox-notify') !== 'off' })

export function syncNotifications() {
  void api.SetNotifications(notifications.on).catch(() => {})
}

export function toggleNotifications() {
  notifications.on = !notifications.on
  localStorage.setItem('tickbox-notify', notifications.on ? 'on' : 'off')
  syncNotifications()
}

package com.miobpf.manager.service

import android.graphics.drawable.Icon
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import com.miobpf.manager.Graph
import com.miobpf.manager.R
import com.miobpf.manager.core.ModuleRepository
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch

/** Quick Settings tile: one-tap start/stop, state kept in sync with the module. */
class MioBpfTileService : TileService() {

    companion object {
        const val PREF_TILE_RUNNING = "tile_running"
    }

    private val serviceScope = CoroutineScope(Dispatchers.Main + SupervisorJob())
    private var refreshJob: Job? = null
    private var toggleJob: Job? = null
    private var confirmed: Boolean? = null
    private var lastIconRes: Int? = null

    private val repository: ModuleRepository
        get() = Graph.repo

    override fun onStartListening() {
        super.onStartListening()
        if (toggleJob?.isActive == true) return
        refreshJob?.cancel()
        // Render the last known state immediately. Never reset to INACTIVE/UNAVAILABLE here:
        // doing so paints one stale frame before the async status query completes.
        val cached = readCachedState()
        confirmed = cached
        if (cached != null) applyTileState(cached, persist = false)
        refreshJob = serviceScope.launch { syncTileState() }
    }

    override fun onStopListening() {
        refreshJob?.cancel()
        super.onStopListening()
    }

    override fun onClick() {
        super.onClick()
        if (toggleJob?.isActive == true) return
        val expected = confirmed ?: return
        refreshJob?.cancel()
        // Keep the known state visible while the toggle is in flight.
        applyTileState(expected, persist = false)
        toggleJob = serviceScope.launch {
            try {
                // Panel/state may have changed while the shade was open.
                val now = repository.status().tileConfirmed
                if (now == expected) {
                    if (expected) repository.stop() else repository.start()
                }
            } catch (error: Exception) {
                if (error is CancellationException) throw error
                // Outcome unknown: only re-read, never re-send the action.
            }
            syncTileState()
        }
    }

    private suspend fun syncTileState() {
        try {
            var status = repository.status()
            for (attempt in 1..8) {
                if (status.tileConfirmed != null) break
                delay(500)
                status = repository.status()
            }
            currentCoroutineContext().ensureActive()
            val state = status.tileConfirmed
            if (state != null) {
                applyTileState(state)
            } else {
                // Transitional state: keep the last known state instead of flashing UNAVAILABLE.
                confirmed?.let { applyTileState(it, persist = false) }
            }
        } catch (error: Exception) {
            if (error is CancellationException) throw error
            currentCoroutineContext().ensureActive()
            // Query failed: keep the cached state; no unconditional updateTile().
        }
    }

    private fun applyTileState(isRunning: Boolean?, persist: Boolean = true) {
        confirmed = isRunning
        val tile = qsTile
        if (tile == null) {
            if (persist) persistState(isRunning)
            return
        }
        val state = when (isRunning) {
            true -> Tile.STATE_ACTIVE
            false -> Tile.STATE_INACTIVE
            null -> Tile.STATE_UNAVAILABLE
        }
        val label = getString(R.string.tile_label)
        val iconRes = if (isRunning == true) R.drawable.ic_qs_active else R.drawable.ic_qs_inactive
        if (tile.state != state || tile.label != label || lastIconRes != iconRes) {
            tile.state = state
            tile.label = label
            tile.icon = Icon.createWithResource(this, iconRes)
            lastIconRes = iconRes
            tile.updateTile()
        }
        if (persist) persistState(isRunning)
    }

    private fun readCachedState(): Boolean? = when (Graph.prefs.getString(PREF_TILE_RUNNING, null)) {
        "true" -> true
        "false" -> false
        else -> null
    }

    private fun persistState(isRunning: Boolean?) {
        if (isRunning == null) return
        val value = isRunning.toString()
        if (Graph.prefs.getString(PREF_TILE_RUNNING, null) != value) {
            Graph.prefs.edit().putString(PREF_TILE_RUNNING, value).apply()
        }
    }

    override fun onTileAdded() {
        super.onTileAdded()
        if (toggleJob?.isActive == true) return
        refreshJob?.cancel()
        val cached = readCachedState()
        confirmed = cached
        if (cached != null) applyTileState(cached, persist = false)
        refreshJob = serviceScope.launch { syncTileState() }
    }

    override fun onDestroy() {
        super.onDestroy()
        serviceScope.cancel()
    }
}

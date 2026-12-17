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

    private val serviceScope = CoroutineScope(Dispatchers.Main + SupervisorJob())
    private var refreshJob: Job? = null
    private var toggleJob: Job? = null
    private var confirmed: Boolean? = null

    private val repository: ModuleRepository
        get() = Graph.repo

    override fun onStartListening() {
        super.onStartListening()
        if (toggleJob?.isActive == true) return
        refreshJob?.cancel()
        applyTileState(null)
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
        applyTileState(null)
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
            applyTileState(status.tileConfirmed)
        } catch (error: Exception) {
            if (error is CancellationException) throw error
            currentCoroutineContext().ensureActive()
            applyTileState(null)
        }
    }

    private fun applyTileState(isRunning: Boolean?) {
        confirmed = isRunning
        val tile = qsTile ?: return
        tile.state = when (isRunning) {
            true -> Tile.STATE_ACTIVE
            false -> Tile.STATE_INACTIVE
            null -> Tile.STATE_UNAVAILABLE
        }
        tile.icon = Icon.createWithResource(
            this,
            if (isRunning == true) R.drawable.ic_qs_active else R.drawable.ic_qs_inactive,
        )
        tile.label = getString(R.string.tile_label)
        tile.updateTile()
    }

    override fun onTileAdded() {
        super.onTileAdded()
        refreshJob?.cancel()
        refreshJob = serviceScope.launch { syncTileState() }
    }

    override fun onDestroy() {
        super.onDestroy()
        serviceScope.cancel()
    }
}

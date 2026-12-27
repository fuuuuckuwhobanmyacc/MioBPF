package com.miobpf.manager

import android.app.Application
import android.content.Context
import android.content.SharedPreferences
import com.miobpf.manager.core.ModuleRepository
import com.miobpf.manager.core.SnapshotStorage
import com.miobpf.manager.core.SnapshotStore

/** Holds process-wide controller dependencies. */
object Graph {
    lateinit var repo: ModuleRepository
        private set
    lateinit var prefs: SharedPreferences
        private set
    /** Cold-start snapshot store; own prefs file so instant-open reads never block on the controller prefs. */
    lateinit var snapshots: SnapshotStore
        private set

    fun init(context: Context) {
        if (!::repo.isInitialized) repo = ModuleRepository(context.applicationContext)
        if (!::prefs.isInitialized) {
            prefs = context.applicationContext.getSharedPreferences("mio_controller", Context.MODE_PRIVATE)
        }
        if (!::snapshots.isInitialized) {
            val snapshotPrefs = context.applicationContext.getSharedPreferences("mio_snapshot", Context.MODE_PRIVATE)
            snapshots = SnapshotStore(SharedPrefsSnapshotStorage(snapshotPrefs))
        }
    }
}

/**
 * SharedPreferences-backed [SnapshotStorage]. Uses commit() instead of apply():
 * the snapshot must reach disk before the process can be killed (the cold-start
 * verification flow force-stops the app right after subscription changes), and
 * writes only happen from Dispatchers.IO so the synchronous commit never blocks
 * the main thread. Failure is best-effort: a stale snapshot degrades to the
 * pre-fix behaviour (empty state until the prefetch lands), never to wrong data.
 */
class SharedPrefsSnapshotStorage(private val prefs: SharedPreferences) : SnapshotStorage {
    override fun read(): String? = prefs.getString(KEY, null)

    override fun write(data: String) {
        prefs.edit().putString(KEY, data).commit()
    }

    private companion object {
        const val KEY = "cold_start_snapshot"
    }
}

class MioBpfApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Graph.init(this)
    }
}
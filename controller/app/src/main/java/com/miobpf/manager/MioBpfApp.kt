package com.miobpf.manager

import android.app.Application
import android.content.Context
import android.content.SharedPreferences
import com.miobpf.manager.core.ModuleRepository

/** Holds process-wide controller dependencies. */
object Graph {
    lateinit var repo: ModuleRepository
        private set
    lateinit var prefs: SharedPreferences
        private set

    fun init(context: Context) {
        if (!::repo.isInitialized) repo = ModuleRepository()
        if (!::prefs.isInitialized) {
            prefs = context.applicationContext.getSharedPreferences("mio_controller", Context.MODE_PRIVATE)
        }
    }
}

class MioBpfApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Graph.init(this)
    }
}

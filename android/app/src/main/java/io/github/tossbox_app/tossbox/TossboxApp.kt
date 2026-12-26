package io.github.tossbox_app.tossbox

import android.app.Application

class TossboxApp : Application() {
    override fun onCreate() {
        super.onCreate()
        // Fora da thread principal: na primeira vez o núcleo cria as chaves do aparelho.
        Thread({ Core.start(this) }, "tossbox-start").start()
    }
}

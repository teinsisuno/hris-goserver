import { ref, watchEffect } from 'vue'

const STORAGE_KEY = 'theme'

/**
 * Preferensi dibaca **sekali saat modul dimuat**, bukan lewat `init()` yang harus
 * dipanggil tiap layout: kalau `isDark` selalu mulai dari `false`, efek di bawah
 * memasang tema terang begitu halaman dimuat dan pilihan pengguna hilang tiap
 * muat ulang.
 *
 * Aturannya sama dengan `GuestLayout` dan skrip di `welcome.blade.php`: pilihan
 * yang tersimpan menang; kalau belum ada, ikuti preferensi sistem.
 */
function preferred() {
    const stored = localStorage.getItem(STORAGE_KEY)

    if (stored) return stored === 'dark'

    return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false
}

const isDark = ref(preferred())

export function useTheme() {
    function apply() {
        document.documentElement.classList.toggle('dark', isDark.value)
    }

    // Yang disimpan hanya saat tombol ditekan. Kalau penyimpanan ikut dikerjakan
    // `apply()` — yang juga dipanggil efek di bawah — nilai 'light' menimpa
    // pilihan pengguna tiap muat ulang, jadi tema gelap tidak pernah bertahan.
    function toggle() {
        isDark.value = !isDark.value
        localStorage.setItem(STORAGE_KEY, isDark.value ? 'dark' : 'light')
    }

    // `flush: 'sync'` supaya kelas di `<html>` berganti pada klik yang sama, bukan
    // satu mikrotask kemudian — `apply` cuma membalik satu kelas, jadi murah.
    watchEffect(apply, { flush: 'sync' })

    return { isDark, toggle }
}

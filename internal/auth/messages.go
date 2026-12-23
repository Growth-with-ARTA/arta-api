package auth

import "arta-api/internal/mail"

// No message repeats the display name: anyone can register someone else's
// address, and the name would let them write text into a mail from ARTA.

func verificationMail(to, link string) mail.Message {
	return mail.Message{To: to, Subject: "Verifikasi email Anda di ARTA", Text: `Halo,

Alamat ini baru saja didaftarkan di ARTA. Buka tautan berikut, lalu isi password yang Anda buat saat mendaftar:

` + link + `

Tautan berlaku 24 jam. Setelah itu akun Anda diperiksa, dan kabarnya kami kirim lewat email.

Tidak ingat passwordnya? Pakai "Lupa password" di halaman masuk.
Kalau bukan Anda yang mendaftar, abaikan email ini.

ARTA
`}
}

func alreadyRegisteredMail(to, webURL string) mail.Message {
	return mail.Message{To: to, Subject: "Anda sudah punya akun ARTA", Text: `Halo,

Ada yang mencoba mendaftar di ARTA dengan alamat ini, padahal akunnya sudah ada. Kalau itu Anda, langsung masuk saja:

` + webURL + `/#/masuk

Tidak ingat passwordnya? Pakai "Lupa password" di halaman itu.
Kalau bukan Anda, abaikan email ini. Tidak ada yang berubah pada akun Anda.

ARTA
`}
}

func resetMail(to, link string) mail.Message {
	return mail.Message{To: to, Subject: "Atur ulang password ARTA", Text: `Halo,

Buka tautan berikut untuk membuat password baru:

` + link + `

Tautan berlaku 1 jam dan hanya bisa dipakai sekali. Setelah diganti, semua perangkat yang masih masuk akan dikeluarkan.

Kalau Anda tidak memintanya, abaikan email ini. Password Anda tidak berubah.

ARTA
`}
}

// queueMail names nobody: the admin reads who it is in the app.
func queueMail(to, webURL string) mail.Message {
	return mail.Message{To: to, Subject: "Ada pendaftar baru di ARTA", Text: `Halo,

Ada akun baru yang emailnya sudah terverifikasi dan menunggu persetujuan Anda:

` + webURL + `/#/pengaturan/persetujuan

ARTA
`}
}

func approvedMail(to, webURL string) mail.Message {
	return mail.Message{To: to, Subject: "Akun ARTA Anda sudah aktif", Text: `Halo,

Pendaftaran Anda disetujui. Silakan masuk:

` + webURL + `/#/masuk

ARTA
`}
}

package employeedata

import "html/template"

// contractPrintTemplateMajalengka follows `data-sample/kuntrak maja.pdf`: the
// Perjanjian Kerja wording and JAM KERJA table of the Majalengka branch.
//
// Two deliberate differences from the Ungaran document, both taken from the
// sample: Pasal 1 writes the start date as dd-Mmm-yy and the salary with two
// decimals (Rp 2.595.368,00), and the document has an extra PASAL 7 about
// company confidentiality.
//
// Every CSS class is prefixed with `mj-` and the font baseline lives on
// `.mj-doc` instead of `body`, so this document can be concatenated with the
// Ungaran one in a single print job without either stealing the other's styles.
var contractPrintTemplateMajalengka = template.Must(template.New("contract-majalengka").Parse(`<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<title>Perjanjian Kerja - {{.EmployeeName}}</title>
<style>
@page { size: A4 portrait; margin: 10mm 11mm; }
* { box-sizing: border-box; }
body { margin: 0; }
.mj-doc { font-family: Arial, Helvetica, sans-serif; font-size: 8.4pt; line-height: 1.45; color: #000; }
.mj-head { display: flex; align-items: center; gap: 10px; border-bottom: 1.6px solid #000; padding-bottom: 4px; }
.mj-logo { flex: 0 0 58px; width: 58px; text-align: center; }
.mj-logo img { width: 56px; height: auto; }
.mj-head-text { flex: 1; text-align: center; }
.mj-company { font-size: 12pt; font-weight: bold; letter-spacing: .2px; }
.mj-tagline { font-size: 9.6pt; font-weight: bold; }
.mj-addr { font-size: 8.4pt; }
.mj-title { text-align: center; margin: 12px 0 0; }
.mj-title .t1 { font-size: 12pt; font-weight: bold; text-decoration: underline; }
.mj-title .t2 { font-size: 9.6pt; font-weight: bold; }
.mj-title .no { font-size: 9.6pt; margin-top: 3px; }
.mj-note { margin: 10px 0 0; text-align: justify; }
.mj-note.tight { margin-top: 3px; }
.mj-parties { width: 100%; border-collapse: collapse; margin-top: 6px; }
.mj-parties td { vertical-align: top; padding: 1px 0; }
.mj-parties td.mark { width: 16px; }
.mj-parties td.lbl { width: 100px; }
.mj-parties td.colon { width: 12px; }
.mj-parties td.val { text-align: justify; }
.mj-pasal { text-align: center; font-size: 9pt; font-weight: bold; margin: 12px 0 2px; }
.mj-list { margin: 0; padding-left: 20px; }
.mj-list > li { margin-bottom: 6px; text-align: justify; }
.mj-list.alpha { list-style-type: lower-alpha; padding-left: 18px; }
.mj-list.alpha > li { margin-bottom: 0; }
.mj-jam { width: 100%; border-collapse: collapse; font-size: 8.2pt; margin-top: 4px; page-break-inside: avoid; }
.mj-jam th, .mj-jam td { border: 1px solid #000; padding: 1px 4px; text-align: center; vertical-align: middle; }
.mj-jam th { font-weight: bold; }
.mj-sign-place { margin: 14px 0 0; }
.mj-sign { width: 100%; border-collapse: collapse; margin-top: 10px; page-break-inside: avoid; }
.mj-sign td { vertical-align: top; font-size: 9.6pt; padding-left: 30pt; }
.mj-sign td.left { width: 62%; }
.mj-sign td.right { width: 38%; }
.mj-sign .role { font-weight: normal; }
.mj-sign .space { height: 52px; }
.mj-sign .ttd-img { display: block; height: 46px; width: auto; max-width: 150px; }
.mj-sign .nm { display: inline-block; text-decoration: underline; }
</style>
</head>
<body>
<div class="mj-doc">
<div class="mj-head">
  <div class="mj-logo">{{if .LogoURL}}<img src="{{.LogoURL}}" alt="Logo">{{end}}</div>
  <div class="mj-head-text">
    <div class="mj-company">{{.CompanyName}}</div>
    <div class="mj-tagline">PRINTING FACTORY</div>
    {{range .CompanyAddress}}<div class="mj-addr">{{.}}</div>{{end}}
    {{if .CompanyPhone}}<div class="mj-addr">Telp : {{.CompanyPhone}}</div>{{end}}
  </div>
</div>

<div class="mj-title">
  <div class="t1">PERJANJIAN KERJA</div>
  <div class="t2">(UNTUK WAKTU TERTENTU)</div>
  <div class="no">NO. {{.ContractNumber}}</div>
</div>

<p class="mj-note">Yang bertanda tangan di bawah ini :</p>

<table class="mj-parties">
<tr><td class="mark">I</td><td class="lbl">Nama</td><td class="colon">:</td><td class="val">{{.PicName}}</td></tr>
<tr><td class="mark"></td><td class="lbl">Jabatan</td><td class="colon">:</td><td class="val">{{.PicPosition}}</td></tr>
</table>

<p class="mj-note tight">Dalam hal ini bertindak untuk dan atas nama {{.CompanyName}}</p>
<p class="mj-note tight">Berkedudukan di {{.BranchAddressText}}, untuk selanjutnya disebut <strong>PIHAK PERTAMA</strong></p>

<table class="mj-parties">
<tr><td class="mark">II</td><td class="lbl">Nama Lengkap</td><td class="colon">:</td><td class="val">{{.EmployeeName}}</td></tr>
<tr><td class="mark"></td><td class="lbl">Tempat/Tgl Lahir</td><td class="colon">:</td><td class="val">{{.BirthInfo}}</td></tr>
<tr><td class="mark"></td><td class="lbl">NIK</td><td class="colon">:</td><td class="val">{{.Nik}}</td></tr>
<tr><td class="mark"></td><td class="lbl">Alamat sekarang</td><td class="colon">:</td><td class="val">{{.EmployeeAddress}}</td></tr>
</table>

<p class="mj-note">Dalam perjanjian kerja ini sebagai karyawan, bertindak untuk dan atas nama sendiri, Untuk selanjutnya disebut <strong>PIHAK KEDUA</strong></p>

<p class="mj-note">Pada hari ini tanggal <strong>{{.StartDate}}</strong> bertempat di Perusahaan {{.CompanyName}} {{.BranchAddressText}}, PIHAK PERTAMA dan PIHAK KEDUA bersama-sama telah sepakat mengadakan Perjanjian Kerja Waktu Tertentu dengan syarat-syarat dan ketentuan sebagai berikut :</p>

<div class="mj-pasal">Pasal 1</div>
<p class="mj-note tight">PIHAK PERTAMA menerima PIHAK KEDUA untuk bekerja di {{.CompanyName}}</p>
<p class="mj-note tight">Untuk waktu selama <strong>{{.Duration}} Bulan</strong> terhitung dari <strong>{{.StartDateShort}}</strong> dan berakhir pada <strong>{{.EndDate}}</strong></p>
<ol class="mj-list">
<li>PIHAK PERTAMA akan memperkerjakan PIHAK KEDUA sebagai karyawan yang akan ditempatkan pada bagian <strong>{{.Position}}</strong></li>
<li>Bila dipandang perlu atas pertimbangan dan kepentingan PIHAK PERTAMA, PIHAK KEDUA bersedia ditempatkan dan dipindahkan pada pekerjaan atau jabatan lain dan atau ditempat lain yang ditetapkan oleh PIHAK PERTAMA.</li>
<li>PIHAK KEDUA bersedia melaksanakan pekerjaan yang ditugaskan oleh PIHAK PERTAMA dengan sebaik-baiknya dan penuh tanggung jawab dengan berpedoman pada peraturan-peraturan yang berlaku di lingkungan Perusahaan.</li>
</ol>

<div class="mj-pasal">Pasal 2</div>
<ol class="mj-list">
<li>PIHAK PERTAMA menetapkan pemberian gaji Pokok kepada PIHAK KEDUA sebesar :
  <div style="padding-left:16px;">- Gaji Pokok&nbsp;&nbsp;: {{.BasicSalaryDecimal}}</div>
  <div style="padding-left:16px;">Pembayaran dilakukan melalui <strong>{{.BankName}}</strong>, setiap tanggal terakhir bulan berjalan, namun sewaktu-waktu dapat berubah sesuai dengan kebijakan perusahaan.</div>
</li>
<li>PIHAK PERTAMA memberikan fasilitas BPJS KESEHATAN, dengan Faskes yang ditunjuk sendiri oleh PIHAK KEDUA.</li>
</ol>

<div class="mj-pasal">Pasal 3</div>
<p class="mj-note tight">Waktu Kerja adalah 7 (Tujuh) jam kerja sehari (Senin s/d Jumat) dan 5 (Lima) jam kerja (Sabtu) sehari dalam seminggu dengan ketentuan jam kerja sebagai berikut :</p>
<table class="mj-jam">
<tr><th colspan="9">JAM KERJA</th></tr>
<tr><th colspan="5">SENIN - JUMAT</th><th colspan="4">SABTU</th></tr>
<tr>
  <th>Jadwal</th><th>Jam Kerja</th><th>Jam Istirahat<br>Normal</th><th>Jam Istirahat<br>Jumat</th><th>Istirahat Lembur</th>
  <th>Jadwal</th><th>Jam Kerja<br>Normal</th><th>Jam Istirahat</th><th>Istirahat<br>Lembur</th>
</tr>
<tr>
  <td rowspan="4">I</td><td>06.30 - 14.30</td><td>10.30 - 11.30</td><td rowspan="4">11.30 - 13.00</td><td>15.30 - 16.30</td>
  <td rowspan="4">I</td><td>06.30 - 12.30</td><td>10.30 - 11.00</td><td rowspan="4">11.00-12.00</td>
</tr>
<tr>
  <td>08.00 - 16.00</td><td>12.00 - 13.00</td><td>16.00 - 17.00</td>
  <td>08.00 - 14.00</td><td>12.00 - 13.00</td>
</tr>
<tr>
  <td>09.00 - 17.00</td><td>12.00 - 13.00</td><td>17.00 - 17.30</td>
  <td>09.00 - 15.00</td><td>12.00 - 13.00</td>
</tr>
<tr>
  <td>10.00 - 18.00</td><td>12.00 - 13.00</td><td>18.00 - 18.30</td>
  <td>10.00 - 16.00</td><td>12.00 - 13.00</td>
</tr>
<tr>
  <td rowspan="2">II</td><td>14.30 - 22.30</td><td>18.00 - 19.00</td><td rowspan="2"></td><td>Tidak lembur</td>
  <td rowspan="2">II</td><td>11.30 - 17.30</td><td>15.00 - 16.00</td><td rowspan="2">Tidak lembur</td>
</tr>
<tr>
  <td>19.30 - 03.30</td><td>00.00 - 01.00</td><td>03.00 - 03.30</td>
  <td>14.30 - 20.30</td><td>18.00 - 19.00</td>
</tr>
<tr>
  <td>III</td><td>22.30 - 06.30</td><td>02.30 - 03.30</td><td></td><td>Tidak lembur</td>
  <td colspan="4"></td>
</tr>
</table>
<p class="mj-note tight">Atau waktu kerja lain yang ditentukan kemudian sesuai dengan kebutuhan PIHAK PERTAMA dan berdasarkan penempatan PIHAK KEDUA oleh PIHAK PERTAMA.</p>

<div class="mj-pasal">PASAL 4</div>
<p class="mj-note tight">Jika PIHAK KEDUA telah mempunyai masa kerja 12 bulan berturut-turut, maka PIHAK PERTAMA akan memberikan hak cuti tahunan sebanyak 12 hari kerja.</p>

<div class="mj-pasal">PASAL 5</div>
<p class="mj-note tight">Kompensasi bagi karyawan PKWT yang berakhir masa kontrak. Uang kompensasi sebagaimana dimaksud diberikan kepada Pekerja/Buruh yang mempunyai masa kerja paling sedikit 1 (satu) bulan secara terus menerus. Dengan perhitungan : Masa Kerja (Bulan) / 12 x Gaji Pokok</p>

<div class="mj-pasal">PASAL 6</div>
<ol class="mj-list">
<li>Ikatan berdasarkan persetujuan kerja ini dapat diputuskan oleh karyawan atau Perusahaan dengan tenggang waktu pemberitahuan satu bulan sebelumnya dan keinginan untuk itu harus diberitahukan secara tertulis oleh pihak yang berkepentingan kepada pihak lainnya.</li>
<li>Jika masa berlaku persetujuan kerja ini berakhir, karyawan tidak akan menuntut apapun dari Perusahaan.</li>
<li>Persetujuan kerja ini dapat dihentikan tanpa tenggang waktu jika terdapat alasan sah yang berikut :
  <ol class="mj-list alpha">
  <li>Pelanggaran yang berat</li>
  <li>Kelakuan atau tindakan karyawan yang bertentangan dengan kewajiban yang berdasarkan persetujuan kerja.</li>
  <li>Penyakit yang diderita karyawan dan yang disembunyikan pada saat persetujuan kerja dimulai.</li>
  </ol>
</li>
<li>Pemutusan hubungan kerja terhadap Pekerja/Buruh karena alasan yang bersifat mendesak yang diatur dalam pasal 6 ayat 3 pada perjanjian kerja bersama, maka pekerja/buruh berhak atas :
  <ol class="mj-list alpha">
  <li>Uang penggantian hak sesuai ketentuan pasal 40 ayat 1</li>
  <li>Uang pisah yang besarnya diatur dalam peraturan perusahaan</li>
  <li>Uang kompensasi untuk PKWT</li>
  </ol>
</li>
<li>Persetujuan kerja ini ditandatangani oleh kedua belah pihak sebagai bukti persetujuan tanpa paksaan dari pihak manapun dan dalam keadaan sehat jasmani dan rohani.</li>
</ol>

<div class="mj-pasal">PASAL 7</div>
<ol class="mj-list">
<li>Karyawan dilarang keras menyebar luaskan rahasia perusahaan, Menduplikasi / mencetak design brand yang di produksi di perusahaan.</li>
<li>Pihak Kedua menjamin Pihak Pertama untuk setiap waktu baik Pihak Kedua dalam melaksanakan tugas dan kewajibannya harus tetap menjaga setiap bentuk informasi dan atau keterangan yang bersifat rahasia atas segala hal yang dilakukan yang berkaitan dengan Lokasi dan atau tugas dan tanggung jawab yang diberikan oleh Pihak Pertama. Untuk itu Pihak Kedua harus tetap menjaga kerahasiaannya dan tidak memberitahukannya kepada siapapun kecuali telah mendapat izin Pihak Pertama, selanjutnya Pihak Kedua harus menjamin bahwa tidak seorangpun akan membuka atau menggunakan keterangan rahasia tersebut.</li>
<li>Karyawan mengerti, paham dan setuju mengenai semua peraturan dan kebijakan perusahaan.</li>
</ol>

<p class="mj-sign-place">Ditandatangani di {{.BranchName}}, pada tanggal : <strong>{{.SignDate}}</strong></p>
<table class="mj-sign">
<tr>
  <td class="left">
    <div class="role">PIHAK PERTAMA</div>
    <div>a/n Perusahaan</div>
    <div class="space">{{if .PicTtdURL}}<img class="ttd-img" src="{{.PicTtdURL}}" alt="Tanda tangan">{{end}}</div>
    <div><span class="nm">{{.PicName}}</span></div>
  </td>
  <td class="right">
    <div class="role">PIHAK KEDUA</div>
    <!-- Baris kosong setinggi "a/n Perusahaan" supaya nama kedua pihak
         duduk di baris yang sama. -->
    <div>&nbsp;</div>
    <div class="space"></div>
    <div><span class="nm">{{.EmployeeName}}</span></div>
  </td>
</tr>
</table>
</div>
</body></html>
`))

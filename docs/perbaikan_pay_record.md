


1. gaji_pokok = employee_period_members snapshot gaji
2. premi = employee_period_members snapshot gaji
3. insentif = employee_period_members snapshot gaji
4. tj_masa_kerja = employee_period_members snapshot gaji
5. tunjangan = employee_period_members snapshot gaji
6. hari_kerja = fixed_working_day / segmen - deduct_day (saat on-the-fly atau sebelum pay_period.end_date hitungnya sum att_prepare.hari_kerja)
7. deduct_day = sum hari_kerja 0,5 + sum hari_kerja -1
8. lm = sum att_prepare.lm
8. lm_count = sum att_prepare.lm_count
9. lembur_count = sum att_prepare.overtime_count
10. gaji = (gaji_pokok / fixed_working_day atau segmen) * hari_kerja
11. upah_lembur = (gaji_pokok + tj_masa_kerja + tunjangan / 173) * (lm_count + lembur_count)
12. premi_hadir = (premi / fixed_working_day atau segmen) * hari_kerja
13. revisi = employee_period_members.revisi
14. gaji_kotor = gaji + insentif + upah_lembur + premi_hadir + tunjangan + revisi 
15. bpjs_tk = employee_bpjs.employee_jht
16. bpjs_ks = employee_bpjs.employee_kesehatan
17. bpjs_pen = employee_bpjs.employee_jp
18. pph = 0
19. cashbon = employee_kasbon.amount
20. pot_kehadiran = gaji_pokok - gaji
21. pblt = nominal tambahan saat di bulatkan 100 untuk gaji bersih. 
22. potongan_lain = employee_period_member.pot_bank
23. gaji_bersih = gaji_kotor - (bpjs_ks + bpjs_tk + bpjs_pen + pph + cashbon + potongan_lain)






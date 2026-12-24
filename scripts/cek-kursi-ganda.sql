-- Pemeriksa yang tidak bergantung pada kode aplikasi. Hasil yang benar: 0 baris.
SELECT bs.seat_id, bs.label, count(*) AS pemilik
FROM booking_seats bs
JOIN bookings b ON b.id = bs.booking_id
WHERE b.status = 'paid'
GROUP BY bs.seat_id, bs.label
HAVING count(*) > 1;

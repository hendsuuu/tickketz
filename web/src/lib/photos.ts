import type { StaticImageData } from "next/image";
import asap from "../images/asap.webp";
import candi from "../images/candi.webp";
import gemuruh from "../images/gemuruh.webp";
import kamera from "../images/kamera.webp";
import lapangan from "../images/lapangan.webp";
import senja from "../images/senja.webp";
import sorot from "../images/sorot.webp";
import taman from "../images/taman.webp";
import tangan from "../images/tangan.webp";

export type Photo = { image: StaticImageData; by: string; license: "CC0 1.0" | "CC BY 2.0"; source: string };

const photo = (image: StaticImageData, by: string, file: string, license: Photo["license"] = "CC0 1.0"): Photo => ({
  image,
  by,
  license,
  source: `https://commons.wikimedia.org/wiki/File:${file}`,
});

export const photos = {
  senja: photo(senja, "Yvette de Wit", "Audience_enjoying_a_concert_(Unsplash).jpg"),
  candi: photo(candi, "Arian Zwegers", "Prambanan_Ramayana_ballet_(6807460364).jpg", "CC BY 2.0"),
  tangan: photo(tangan, "Desi Mendoza", "Concert(byDesiMendoza).JPG"),
  sorot: photo(sorot, "Linda Xu", "Guitarist_in_the_spotlight_(Unsplash).jpg"),
  gemuruh: photo(gemuruh, "Daniel Robert", "Smoke_and_light_beams_(Unsplash).jpg"),
  taman: photo(taman, "Redd Angelo", "Concert_in_Gallagher_Park_(Unsplash).jpg"),
  lapangan: photo(lapangan, "Rob Bye", "At_the_back_of_a_concert_venue_(Unsplash).jpg"),
  asap: photo(asap, "Raphael Schaller", "Concert-Smoke_(Unsplash).jpg"),
  kamera: photo(kamera, "Maxime Bhm", "Concert_%C3%A0_Paris_(4Ixxu74o06E).jpg"),
};

const own: Record<string, Photo> = {
  "Senja di Pelabuhan": photos.senja,
  "Gamelan Listrik": photos.candi,
  "Riuh Kota Tua": photos.tangan,
  "Malam Tanpa Listrik": photos.sorot,
  "Gemuruh Timur": photos.gemuruh,
  "Pesta Panen": photos.taman,
};
const general = [photos.lapangan, photos.asap, photos.kamera];

// Konser lain mendapat salah satu foto umum. Judul yang sama selalu mendapat foto yang sama.
export function photoOf(title: string): StaticImageData {
  let sum = 0;
  for (const char of title) sum += char.codePointAt(0) ?? 0;
  return ((Object.hasOwn(own, title) && own[title]) || general[sum % general.length] || photos.lapangan).image;
}

import type { Metadata } from "next";

import { ContactForm } from "@/components/contact/ContactForm";
import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { getContactPageData } from "@/lib/contact-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Contact", description: "Contactez l’équipe de la plateforme en toute sécurité.", alternates: { canonical: "/contact" } };

export default async function ContactPage() {
  const data = await getContactPageData();
  const settings = data.settings;
  return <main className="contact-native-page pb-104">
    <div className="container mt-32">
      <div className="bg-white p-16 rounded-32 contact-native-card">
        <div className="row">
          <div className="col-12 col-lg-4" id="contact-privacy"><ContactInformation settings={settings} /></div>
          <div className="col-12 col-lg-8 mt-24 mt-lg-0" id="contact-form"><ContactForm initialToken={data.form_token} /></div>
        </div>
      </div>
      {typeof settings.latitude === "number" && typeof settings.longitude === "number" ? <MapCard latitude={settings.latitude} longitude={settings.longitude} /> : null}
    </div>
  </main>;
}

function ContactInformation({ settings }: { settings: Awaited<ReturnType<typeof getContactPageData>>["settings"] }) {
  const groups = [
    { icon: "call", title: "Téléphone", values: settings.phone_numbers },
    { icon: "sms", title: "E-mail", values: settings.email_addresses },
    { icon: "location", title: "Adresse", values: settings.address ? [settings.address] : [] },
  ] as const;
  return <aside className="d-flex flex-column bg-primary p-20 rounded-16 w-100 h-100 contact-native-info">
    <div>{groups.map((group) => <div className="d-flex align-items-start contact-native-info__group" key={group.title}><Icon className="text-white" name={group.icon} size={30} /><div className="ml-8"><h2 className="font-16 font-weight-bold text-white">{group.title}</h2>{group.values.length ? group.values.map((value) => <p className="font-14 text-white mt-8 preserve-lines" key={value}>{value}</p>) : <p className="font-14 text-white mt-8">Non défini</p>}</div></div>)}</div>
    {settings.additional_title && settings.additional_body ? <div className="contact-page-additional-information-card bg-white p-16 rounded-12 mt-auto"><h3 className="font-14 font-weight-bold">{settings.additional_title}</h3><p className="mt-8 mb-0 font-12 text-gray-500 preserve-lines">{settings.additional_body}</p>{settings.additional_image ? <div className="contact-page-adif__image d-flex-center"><ResilientImage alt="" className="img-fluid" fallback={<Icon className="text-primary" name="message-question" size={42} />} height={94} src={assetURL(settings.additional_image)} unoptimized width={94} /></div> : null}</div> : null}
  </aside>;
}

function MapCard({ latitude, longitude }: { latitude: number; longitude: number }) {
  const link = `https://www.openstreetmap.org/?mlat=${latitude}&mlon=${longitude}#map=14/${latitude}/${longitude}`;
  return <a className="contact-native-map mt-24 rounded-16 d-flex-center text-decoration-none" href={link} rel="noreferrer" target="_blank"><span className="contact-native-map__pin d-flex-center rounded-circle"><Icon name="location" size={30} /></span><span className="sr-only">Ouvrir l’adresse sur OpenStreetMap</span></a>;
}

function assetURL(path: string) { return /^https?:\/\//i.test(path) ? path : `/${path.replace(/^\/+/, "")}`; }

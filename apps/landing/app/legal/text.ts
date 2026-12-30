// Content, all rights reserved. See NOTICE.

import { product } from '../../shared/product'

// The own sections of the privacy page of Cashflut: what the web app processes, and what the browser
// stores for the web app and the documentation beyond the shared text of the library. They describe the code as it is: a change of
// what the app stores, sends or deletes changes this text in both languages. The German text is the
// binding one.

export type LegalLocale = 'de-DE' | 'en-US'

/** What an installation switches on. A section with a feature shows only when it is on. */
export type Feature = 'files' | 'push'

export interface PrivacySection {
  id: string
  feature?: Feature
  title: string
  paragraphs: readonly string[]
}

export const privacySections: Record<LegalLocale, readonly PrivacySection[]> = {
  'de-DE': [
    {
      id: 'scope',
      title: 'Geltungsbereich',
      paragraphs: [
        `Diese Datenschutzerklärung gilt für diese Website, für die Dokumentation von ${product} und für die Web-App ${product} mit ihrem Server. ${product} zeigt Bankkonten, Salden und Umsätze einer Person und ihres Haushalts. Anmelden kann sich nur, wessen E-Mail-Adresse wir zugelassen haben. Was diese Erklärung zum Hosting, zur Verschlüsselung der Übertragung und zu Server-Log-Dateien sagt, gilt auch für die Dokumentation und die Web-App.`,
      ],
    },
    {
      id: 'account',
      title: 'Konto und Anmeldung',
      paragraphs: [
        `Beim ersten Mal melden Sie sich über einen Anmeldedienst (OpenID Connect) an, den wir festgelegt haben. Er erfährt, dass und wann Sie sich über ihn bei ${product} anmelden oder eine Änderung bestätigen. Wir fragen die Berechtigungen „openid profile email“ an und speichern die Adresse des Dienstes, die Kennung, unter der er Sie führt, Ihre E-Mail-Adresse, Ihren Namen und die Zeitpunkte, zu denen Ihr Konto angelegt und geändert wurde. Die E-Mail-Adresse Ihres Kontos übernehmen wir bei jeder Anmeldung über den Dienst neu, den Namen nur bei der ersten. Danach ändern Sie den Namen selbst. Ein Token des Dienstes bewahren wir nicht auf.`,
        'Wenn Sie möchten, legen Sie ein Passwort, Passkeys oder eine Authenticator-App fest. Dann speichern wir einen Hash des Passworts, zu jedem Passkey seine Kennung, seinen öffentlichen Schlüssel und einen Zähler, das verschlüsselte Geheimnis der App und Hashes der Wiederherstellungscodes. Fingerabdruck oder Gesicht verlassen Ihr Gerät nicht. Ein Bild, das Sie hochladen, speichern wir verkleinert. Außer Ihnen sieht es niemand.',
        `Die zugelassenen E-Mail-Adressen stehen in den Einstellungen des Servers. ${product} prüft sie bei jeder Anfrage.`,
        'Für jede Anmeldung speichern wir eine Sitzung mit einem Hash ihres Tokens, also einen Prüfwert, der das Token nicht enthält, einen Prüfwert gegen gefälschte Anfragen und ihre Zeitpunkte. Sie endet, wenn Sie sich abmelden oder ein neues Passwort festlegen, sonst in der Voreinstellung nach 7 Tagen. Für eine begonnene Anmeldung speichern wir Prüfwerte und, sobald der Anmeldedienst geantwortet hat, die Kennung und die E-Mail-Adresse, die er nennt. Sie gilt 5 Minuten. Abgelaufene Einträge löscht der Server regelmäßig.',
        'Grundlage ist Art. 6 Abs. 1 lit. b DSGVO, für den Schutz vor fremdem Zugriff Art. 6 Abs. 1 lit. f DSGVO.',
      ],
    },
    {
      id: 'bank-access',
      title: 'Bankzugang über Enable Banking',
      paragraphs: [
        `Wenn Sie eine Bank verbinden, liest ${product} Ihre Konten über den Dienst der Enable Banking Oy. Dafür registrieren Sie dort eine eigene Anwendung und stimmen dem Zugriff bei Ihrer Bank zu. ${product} liest nur und löst keine Zahlung aus.`,
        'Wir speichern die Kennung Ihrer Anwendung und ihren privaten Schlüssel, zu jeder Verbindung den Namen und das Land der Bank, die Kennung der Sitzung, den Zustand und das Ende Ihrer Zustimmung sowie zu jedem Abruf die Zeitpunkte, die Zahl der neuen Umsätze und einen Fehlercode. Den privaten Schlüssel und die Kennung der Sitzung verschlüsseln wir.',
        `An Enable Banking senden wir die Bank, die Sprache der App, die Adresse, zu der Sie zurückkehren, die Kennungen Ihrer Anwendung, der Sitzung und der Konten und den Zeitraum des Abrufs. Von dort erhalten wir Ihre Konten, Salden sowie gebuchte und vorgemerkte Umsätze. Nach Ihrer Zustimmung und nach Zeitplan ruft ${product} diese Daten insgesamt höchstens viermal in 24 Stunden je Verbindung ab.`,
        'Die Logos der Banken holt unser Server von Enable Banking und liefert sie selbst aus. Ihr Browser ruft dafür keine Adresse von Enable Banking auf, sodass Enable Banking aus dem Anzeigen eines Logos weder Ihre IP-Adresse noch Browserinformationen erhält.',
        `Wenn Sie „Jetzt abrufen“ wählen, übermittelt ${product} Ihre IP-Adresse und Browserinformationen an Enable Banking und Ihre Bank. So kann die Bank erkennen, dass Sie den Abruf selbst angefordert haben. ${product} speichert diese Angaben verschlüsselt in der Warteschlange und löscht sie, sobald der Abruf endet oder abbricht.`,
        `Wenn Sie die Verbindung entfernen, beendet ${product} die Zustimmung bei der Bank. Antwortet deren Schnittstelle nicht, läuft die Zustimmung von selbst ab. Die Konten und Umsätze bleiben gespeichert, bis Sie das Konto in ${product} löschen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.`,
      ],
    },
    {
      id: 'depots',
      title: 'Depots über Parqet',
      paragraphs: [
        `Wenn Sie ein Depot über Parqet verbinden, liest ${product} Ihre Portfolios über die Schnittstelle dieses Dienstes. Dafür legen Sie in Ihrem Parqet-Konto eine eigene private Integration an und erlauben dort den Lesezugriff. ${product} handelt nicht und startet keinen Abruf bei Ihrem Broker.`,
        'An Parqet senden wir die Kennung Ihrer Integration, die Adresse, zu der Sie zurückkehren, Prüfwerte der Anmeldung und danach das Zugriffstoken, die Kennungen Ihrer Portfolios und deren Währung. Von dort erhalten wir die Namen Ihrer Portfolios und Broker sowie zu jeder Position Name, ISIN, Stückzahl, Kaufkurs, Kurs, Wert, Gewinn oder Verlust und den Zeitpunkt des Kurses, außerdem Ihre Guthaben. Aktivierte Konten ruft der Server einmal am Tag ab und wenn Sie „Jetzt lesen“ wählen.',
        'Wir speichern die Kennung Ihrer Integration, die Namen und Kennungen der Portfolios und die Kennungen ihrer Teile, die Zeitpunkte der Abrufe mit einem Fehlercode sowie zu jedem verknüpften Konto einen Wert je Tag mit seinen Positionen. Die Zugriffstoken verschlüsseln wir. Gehört ein verknüpftes Konto zum Haushalt, sehen dessen Mitglieder Wert und Positionen, aber weder die Verbindung noch das Portfolio.',
        `Wenn Sie die Verbindung entfernen, löscht ${product} die Zugriffstoken. Die Integration löschen Sie selbst bei Parqet. Bereits gespeicherte Werte bleiben, bis Sie das Konto in ${product} löschen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.`,
      ],
    },
    {
      id: 'finances',
      title: 'Konten, Umsätze und Ihre Eingaben',
      paragraphs: [
        'Zu einem Konto speichern wir Name, Art, Währung, IBAN und Salden sowie Name und Land der Bank. Die Bank stammt aus der Verbindung, oder Sie wählen sie bei einem Konto ohne Verbindung selbst. Zu einem Umsatz speichern wir die Daten der Buchung und der Wertstellung, Betrag, Währung, Name und IBAN der Gegenseite, Verwendungszweck, den Buchungscode der Bank und die Händlerkategorie, bei gebuchten Umsätzen außerdem die Rohantwort der Bank.',
        `Wenn Sie eine Datei importieren (CAMT.053 oder CSV), liest ${product} sie und bewahrt die Datei nicht auf. Gespeichert werden die Umsätze und Salden daraus, zu jeder Zeile ihr ursprünglicher Inhalt, der Zeitpunkt und der Zeitraum des Imports und Ihre Zuordnung der Spalten.`,
        'Außerdem speichern wir, was Sie selbst anlegen: Konten und Depots von Hand, Zinssätze mit Laufzeiten, Kategorien und Regeln, Verträge mit Notizen, Budgets, Sparziele, Projekte und Steuermarkierungen mit Notizen. Eine Steuermarkierung enthält eine Kopie von Buchungstag, Betrag, Währung und Name der Gegenseite.',
        `Die Rohantworten der Bank und den ursprünglichen Inhalt importierter Zeilen verschlüsseln wir mit AES-256-GCM. Die übrigen Angaben stehen lesbar in der Datenbank, damit ${product} darin suchen und rechnen kann. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.`,
      ],
    },
    {
      id: 'household',
      title: 'Haushalt',
      paragraphs: [
        'Wenn Sie einem Haushalt angehören, sehen die anderen Mitglieder Ihren Namen, Ihre E-Mail-Adresse und Ihre Anteile, aber nicht Ihr Bild. Sie sehen auch die Konten des Haushalts mit allen Salden, Umsätzen und Verträgen sowie seine Kategorien, Regeln, Budgets, Sparziele und Projekte. Ihre persönlichen Konten, Ihren Bankzugang und Ihre Steuermarkierungen sehen sie nicht.',
        `Zu einer Einladung speichern wir die eingeladene E-Mail-Adresse, wer eingeladen hat, den Zustand und die Zeitpunkte. Wir versenden Einladungen nicht per E-Mail. Die eingeladene Person sieht nach ihrer Anmeldung den Namen des Haushalts und Ihren Namen mit Ihrer E-Mail-Adresse. Eine Einladung gilt 14 Tage. Ihr Eintrag bleibt gespeichert, bis der Haushalt endet oder eine der beiden Personen ihr ${product}-Konto löscht.`,
        'Wenn Sie den Haushalt verlassen, werden die Konten, die Sie verwalten, wieder persönlich. Hat ein anderes Mitglied einen Umsatz davon für seine Steuer markiert, behält es die Kopie in seiner Markierung, bis diese oder der Umsatz gelöscht wird. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'files',
      feature: 'files',
      title: 'Belege, Vertragsdokumente und Kontobilder',
      paragraphs: [
        'Sie können Belege zu Steuermarkierungen, Dokumente zu Verträgen und ein Bild zu einem Konto ohne Bankverbindung hochladen. Unser Server verschlüsselt jede Datei mit AES-256-GCM, bevor er sie im Dateispeicher ablegt. Typ und Größe der Datei stehen lesbar in der Datenbank, bei Belegen und Dokumenten auch der Name.',
        'Belege sehen nur Sie. Dokumente zu einem Vertrag des Haushalts sehen alle Mitglieder, und jedes Mitglied kann sie löschen. Das Bild eines Kontos sehen alle, die das Konto sehen. Löschen kann es nur, wer das Konto verwaltet. Wird eine Datei gelöscht, auch zusammen mit ihrer Markierung, ihrem Vertrag oder dem Konto, entfernt der Server sie innerhalb weniger Minuten aus dem Dateispeicher, sobald dieser erreichbar ist. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'push',
      feature: 'push',
      title: 'Mitteilungen',
      paragraphs: [
        'Mitteilungen erhalten Sie nur auf Geräten, auf denen Sie sie einschalten. Dann speichern wir die Adresse Ihres Geräts beim Push-Dienst, zwei Schlüssel Ihres Browsers und Ihre Sprache, außerdem Ihre Auswahl, worüber Sie informiert werden möchten, und Ihren Betrag für die Warnung. Damit Sie dieselbe Warnung zu Umsätzen, zum Restbetrag oder zu Kündigungsfristen nur einmal erhalten, speichern wir je nach Warnung Kennungen, ein Datum oder eine Währung. Bei der nächsten Prüfung dieser Warnungen löschen wir Einträge, die älter als 90 Tage sind. Die Prüfung läuft nur, wenn Sie mindestens ein Gerät angemeldet und mindestens eine dieser Warnungen eingeschaltet haben. Für Hinweise auf eine auslaufende Zustimmung oder einen fehlgeschlagenen Abruf speichern wir gesondert an der Bankverbindung, wann die Zustimmung endet oder wann wir Sie über den Fehler informiert haben.',
        'Den Push-Dienst bestimmt Ihr Browser, betrieben wird er in der Regel von dessen Hersteller, zum Beispiel Google, Apple, Mozilla oder Microsoft. Er kann Daten auch außerhalb der Europäischen Union verarbeiten. Er erhält die Adresse Ihres Geräts, den Zeitpunkt und eine verschlüsselte Nachricht. Sie enthält nur die Art der Mitteilung und die Sprache, aber keinen Namen, keine Bank und keinen Betrag.',
        'Wenn Sie die Mitteilungen auf einem Gerät ausschalten oder sich dort abmelden, fordert die App den Server auf, die Angaben zu diesem Gerät zu löschen. Schlägt die Anfrage fehl, können die Angaben auch nach der Abmeldung gespeichert bleiben, bis ein erneuter Versuch gelingt. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO.',
      ],
    },
    {
      id: 'model',
      title: 'Sprachmodell',
      paragraphs: [
        'Ohne eingeschaltetes Modell sendet Cashflut keine Finanzdaten an einen Modellanbieter. Für Ihren persönlichen Bereich entscheiden Sie selbst. Im Haushalt müssen alle aktuellen Mitglieder den Anbieter bestätigen. Sie können das Modell für den jeweiligen Bereich jederzeit ausschalten.',
        'Bei einem eigenen Modell erhält der Anbieter, den Sie oder ein Haushaltsmitglied eingetragen haben, die Daten dieses Bereichs. Es gilt der Vertrag der Person, die den Schlüssel bereitstellt. Der Anbieter kann die Daten auch außerhalb Deutschlands verarbeiten. Ein Verbindungstest sendet nur erfundene Daten.',
        'Für einen Vorschlag zur Kategorie erhält das Modell je Umsatz den Namen der Gegenseite und den Verwendungszweck, jeweils höchstens 500 Zeichen, den Betrag mit Währung, die Händlerkategorie und die Namen der Kategorien. Für eine Frage erhält es Ihre Frage, bis zu fünf Fragen davor mit ihren Abfragen, die Namen Ihrer Kategorien, das Datum und die Ergebnisse der Abfragen. Das sind Summen, Verträge und höchstens 20 Umsätze je Suche mit Datum, Name, Verwendungszweck und Betrag.',
        `Vor dem Senden ersetzt unser Server IBANs, Kartennummern, Zahlen ab acht Ziffern und die Namen der Personen, die ${product} hier nutzen. Ein falsch geschriebener Name, ein Spitzname oder der Name einer anderen Person kann trotzdem beim Modell ankommen.`,
        'Die Anfragen an das Modell und seine Rohantworten speichern wir nicht. Vorschläge bleiben gespeichert, bis Sie sie annehmen oder verwerfen oder der Bereich ausgeschaltet wird. Ihre Fragen mit Antworten und Ergebnissen bleiben, bis Sie die Unterhaltung löschen. Unterhaltungen mit Zahlen des Haushalts löschen wir auch, wenn Sie ihn verlassen. Grundlage ist Art. 6 Abs. 1 lit. b DSGVO, für die Daten anderer Personen Art. 6 Abs. 1 lit. f DSGVO.',
        'Wenn Sie das Modell des Betreibers wählen, erhält dessen Anbieter die Daten des jeweiligen Bereichs. Die Anbieterangaben auf dieser Seite gelten nur für das Modell des Betreibers.',
      ],
    },
    {
      id: 'third-parties',
      title: 'Daten von Personen ohne Konto',
      paragraphs: [
        `Umsätze und Verträge enthalten Namen, IBANs und Verwendungszwecke von Personen, die ${product} nicht nutzen. Wir erhalten sie von der Bank, aus einer importierten Datei oder durch eine Eingabe. Von einer eingeladenen Person speichern wir die E-Mail-Adresse, wie im Abschnitt „Haushalt“ beschrieben.`,
        'Grundlage ist Art. 6 Abs. 1 lit. f DSGVO. Das berechtigte Interesse ist, dass eine Person ihre eigenen Zahlungen überblicken und Konten mit ihrem Haushalt teilen kann.',
      ],
    },
    {
      id: 'deletion',
      title: 'Export und Löschen',
      paragraphs: [
        `Unter „Einstellungen“ laden Sie Ihre Konten und Umsätze als CSV und Ihre Daten mit Anzeigenamen und Bild als JSON herunter. Passwort, Passkeys und Codes sind nicht enthalten. Ihre Daten bleiben gespeichert, bis Sie sie löschen oder Ihr ${product}-Konto löschen.`,
        `Bei eingerichtetem Mailversand erhält der Maildienst Ihre Adresse und die Nachricht mit dem Bestätigungslink. Sie bestätigen bei Bedarf Ihre Adresse und danach die Löschung über einen eigenen Link. Ohne Mailversand genügt eine erneute Anmeldung. Erst mit der Bestätigung verlieren Sie den Zugang. Die Löschung ist gesperrt, wenn andere Mitglieder dadurch Konten oder Steuermarkierungen verlieren würden. ${product} beendet Bankfreigaben, wartet auf die Bestätigung der Bank und löscht Ihre Anmeldedaten, Ihr Bild, gespeicherte Zugangsdaten für Parqet und Ihre persönlichen Finanzdaten und Gespräche. Entfernen Sie die Integration selbst bei Parqet. Dateien werden zur Löschung vorgemerkt. Gemeinsame Daten bleiben für die übrigen Mitglieder erhalten. Die frühere Konto-ID und Zeitangaben bleiben zur Kontrolle der Löschung gespeichert.`,
        'Wenn Sie sich nicht mehr anmelden können, löschen wir Ihr Konto auf Anfrage. In Sicherungskopien der Datenbank sind gelöschte Daten noch enthalten, bis die Sicherungskopien ablaufen.',
      ],
    },
    {
      id: 'api-log',
      title: 'Protokoll der Web-App und IP-Adresse',
      paragraphs: [
        'Der Server der Web-App protokolliert zu jeder Anfrage Zeitpunkt, Methode, das Muster des Pfads, Status, Größe, Dauer und eine Kennung der Anfrage. Dieses Protokoll enthält keine IP-Adresse, keinen Namen, keine IBAN, keinen Verwendungszweck und keinen Betrag.',
        'Um die Anmeldung und die Rückkehr von der Bank oder von Parqet vor Missbrauch zu schützen, zählt der Server die Aufrufe je IPv4-Adresse oder je IPv6-Netz mit dem Präfix /64. Der Server speichert die Adresse oder das Netz dafür nur im Arbeitsspeicher. Grundlage ist unser berechtigtes Interesse an diesem Schutz nach Art. 6 Abs. 1 lit. f DSGVO.',
      ],
    },
    {
      id: 'cookies',
      title: 'Cookies',
      paragraphs: [
        'Diese Website setzt keine Cookies. Der Server der Web-App setzt „__Host-cashflut_account“, das Sie angemeldet hält, und „__Host-cashflut_csrf“, das gefälschte Anfragen anderer Websites verhindert. Beide gelten, bis Sie sich abmelden oder die Sitzung endet.',
        'Für eine Anmeldung oder Bestätigung setzt der Server weitere Cookies, die 5 Minuten gelten: „__Host-cashflut_oidc“ ordnet die Antwort des Anmeldedienstes Ihrem Browser zu, „__Host-cashflut_name“ enthält bis zum Ende der Anmeldung den Namen, den der Dienst nennt, und „__Host-cashflut_passkey“ gehört zur Anmeldung mit einem Passkey.',
        'Die Web-App setzt „sidebar_state“ erst, wenn Sie die Seitenleiste auf einem breiten Bildschirm ein- oder ausklappen. Es merkt sich, ob sie offen ist, und gilt 7 Tage.',
        'Die Dokumentation setzt ein Cookie erst, wenn Sie in der API-Referenz eine Auswahl treffen: „duxt-request-sample“ merkt sich die Programmiersprache der Beispiele und „duxt-request-body-view“ die Ansicht der Eingabe. Beide gelten 1 Jahr.',
        'Die Cookies sind für die Funktionen nötig, die Sie aufrufen (§ 25 Abs. 2 Nr. 2 TDDDG). Sie können sie in den Einstellungen Ihres Browsers löschen.',
      ],
    },
  ],
  'en-US': [
    {
      id: 'scope',
      title: 'Scope',
      paragraphs: [
        `This privacy policy applies to this website, to the documentation of ${product} and to the ${product} web app with its server. ${product} shows the bank accounts, balances and transactions of a person and their household. Only a person whose email address we have admitted can sign in. What this policy says about hosting, the encryption of the transfer and server log files also applies to the documentation and the web app.`,
      ],
    },
    {
      id: 'account',
      title: 'Account and sign-in',
      paragraphs: [
        `The first time, you sign in through a sign-in service (OpenID Connect) that we have chosen. It learns that and when you sign in to ${product} or confirm a change through it. We ask for the scopes "openid profile email" and store the address of the service, the ID under which it knows you, your email address, your name and the times at which your account was created and changed. We take over the email address of your account again at each sign-in through the service, and the name only at the first. After that, you change the name yourself. We keep no token of the service.`,
        'If you want, you set up a password, passkeys or an authenticator app. We then store a hash of the password, for each passkey its ID, its public key and a counter, the encrypted secret of the app, and hashes of the recovery codes. Your fingerprint or face does not leave your device. We store a reduced copy of a picture that you upload. Nobody but you sees it.',
        `The admitted email addresses are in the settings of the server. ${product} checks them on every request.`,
        'For each sign-in we store a session with a hash of its token, a check value that does not contain the token, a check value against forged requests, and its times. It ends when you sign out or set a new password, otherwise after 7 days by default. For a started sign-in we store check values and, once the sign-in service has answered, the ID and the email address that it names. It is valid for 5 minutes. The server deletes expired entries regularly.',
        'The basis is Art. 6(1)(b) GDPR, for the protection against access by others Art. 6(1)(f) GDPR.',
      ],
    },
    {
      id: 'bank-access',
      title: 'Bank access through Enable Banking',
      paragraphs: [
        `If you connect a bank, ${product} reads your accounts through the service of Enable Banking Oy. For this you register an application of your own there and consent to the access at your bank. ${product} only reads and makes no payment.`,
        'We store the ID of your application and its private key, for each connection the name and the country of the bank, the ID of the session, the state and the end of your consent, and for each sync the times, the number of new transactions and an error code. We encrypt the private key and the ID of the session.',
        `We send Enable Banking the bank, the app language, the address you return to, the IDs of your application, the session and the accounts, and the period to read. From there we receive your accounts, balances, and booked and pending transactions. ${product} reads these data after consent and on a schedule, up to four times in total per connection in 24 hours.`,
        'Our server fetches the logos of the banks from Enable Banking and serves them itself. Your browser calls no address of Enable Banking for them, so Enable Banking receives neither your IP address nor browser information when a logo is shown.',
        `When you choose “Sync now”, ${product} sends your IP address and browser information to Enable Banking and your bank so the bank can tell that you requested the sync yourself. ${product} encrypts these details in the queue and deletes them when the sync finishes, fails or stops.`,
        `If you remove the connection, ${product} ends the consent at the bank. If the interface of the bank does not answer, the consent expires by itself. The accounts and transactions stay stored until you delete the account in ${product}. The basis is Art. 6(1)(b) GDPR.`,
      ],
    },
    {
      id: 'depots',
      title: 'Depots through Parqet',
      paragraphs: [
        `If you connect a depot through Parqet, ${product} reads your portfolios through the interface of this service. For this you create a private integration of your own in your Parqet account and allow the read access there. ${product} does not trade and starts no sync with your broker.`,
        'We send Parqet the ID of your integration, the address you return to, check values of the sign-in and then the access token, the IDs of your portfolios and their currency. From there we receive the names of your portfolios and brokers, for each position the name, the ISIN, the number of shares, the purchase price, the price, the value, the gain or loss and the time of the price, and your cash. The server reads enabled accounts once a day and when you choose “Read now”.',
        'We store the ID of your integration, the names and IDs of the portfolios and the IDs of their parts, the times of the reads with an error code, and for each linked account one value per day with its positions. We encrypt the access tokens. If a linked account belongs to the household, its members see the value and the positions, but neither the connection nor the portfolio.',
        `If you remove the connection, ${product} deletes the access tokens. You delete the integration at Parqet yourself. Values that are already stored stay until you delete the account in ${product}. The basis is Art. 6(1)(b) GDPR.`,
      ],
    },
    {
      id: 'finances',
      title: 'Accounts, transactions and your entries',
      paragraphs: [
        'For an account we store the name, kind, currency, IBAN and balances, and the name and country of the bank. The bank comes from the connection, or you choose it for an account without one. For a transaction we store the booking date and the value date, amount, currency, name and IBAN of the other side, purpose, the booking code of the bank and the merchant category, and for a booked transaction also the raw answer of the bank.',
        `If you import a file (CAMT.053 or CSV), ${product} reads it and does not keep the file. Stored are the transactions and balances in it, the original content of each row, the time and the period of the import and your assignment of the columns.`,
        'We also store what you create yourself: accounts and depots kept by hand, interest rates with terms, categories and rules, contracts with notes, budgets, savings goals, projects and tax marks with notes. A tax mark holds a copy of the booking date, the amount, the currency and the name of the other side.',
        `We encrypt the raw answers of the bank and the original content of imported rows with AES-256-GCM. The other data is readable in the database, so that ${product} can search it and calculate with it. The basis is Art. 6(1)(b) GDPR.`,
      ],
    },
    {
      id: 'household',
      title: 'Household',
      paragraphs: [
        'If you belong to a household, the other members see your name, your email address and your shares, but not your picture. They also see the accounts of the household with all balances, transactions and contracts, and its categories, rules, budgets, savings goals and projects. They do not see your personal accounts, your bank access and your tax marks.',
        `For an invitation we store the invited email address, who sent the invitation, the state and the times. We do not email invitations. After signing in, the invited person sees the name of the household and your name with your email address. An invitation is valid for 14 days. Its entry stays stored until the household ends or one of the two people deletes their ${product} account.`,
        'If you leave the household, the accounts you manage become personal again. If another member marked one of their transactions for their taxes, that member keeps the copy in their mark until the mark or the transaction is deleted. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'files',
      feature: 'files',
      title: 'Receipts, contract documents and account pictures',
      paragraphs: [
        'You can upload receipts for tax marks, documents for contracts and a picture for an account without a bank connection. Our server encrypts each file with AES-256-GCM before it puts it into the file store. The type and size of the file are readable in the database, for receipts and documents also the name.',
        'Only you see receipts. All members see the documents of a contract of the household, and each member can delete them. Everyone who sees an account sees its picture. Only the manager of the account can delete it. If a file is deleted, also together with its mark, its contract or the account, the server removes it from the file store within a few minutes, as soon as the store can be reached. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'push',
      feature: 'push',
      title: 'Notifications',
      paragraphs: [
        'You get notifications only on devices on which you switch them on. We then store the address of your device at the push service, two keys of your browser and your language, and also your choice of what you want to hear about and your amount for the warning. To avoid duplicate alerts about transactions, money left over or cancellation deadlines, we store IDs, a date or a currency depending on the alert. The next check for these alerts deletes records older than 90 days. This check runs only if you have at least one registered device and at least one of these alerts turned on. For notices about expiring consent or a failed sync, we store separate timestamps on the bank connection. They record when consent expires or when we notified you of the failure.',
        'Your browser determines the push service, which is usually run by its vendor, for example Google, Apple, Mozilla or Microsoft. It can also process data outside the European Union. It receives the address of your device, the time and an encrypted message. The message holds only the kind of notification and the language, but no name, no bank and no amount.',
        'If you switch notifications off on a device or sign out there, the app asks the server to delete the data about that device. If the request fails, the data may remain after sign-out until the app tries again and succeeds. The basis is Art. 6(1)(b) GDPR.',
      ],
    },
    {
      id: 'model',
      title: 'Language model',
      paragraphs: [
        'Cashflut sends no financial data to a model provider unless you enable a model. You decide for your personal area. For a household, every current member must confirm the provider. You can turn the model off for either area at any time.',
        'If you use your own model, the provider you or a household member entered receives data from that area under the contract of the person who supplied the key. The provider may process the data outside Germany. A connection test sends only invented data.',
        'For a suggested category the model receives, for each transaction, the name of the other side and the purpose, each at most 500 characters, the amount with its currency, the merchant category and the names of the categories. For a question it receives your question, up to five questions before it with their queries, the names of your categories, the date and the results of the queries. These are sums, contracts and at most 20 transactions per search with date, name, purpose and amount.',
        `Before sending, our server replaces IBANs, card numbers, numbers of eight digits or more and the names of the people who use ${product} here. A misspelled name, a nickname or the name of another person can still reach the model.`,
        'We do not store the requests to the model or its raw answers. Suggestions stay stored until you accept or dismiss them or the area is switched off. Your questions with their answers and results stay until you delete the conversation. We also delete conversations with figures of the household when you leave it. The basis is Art. 6(1)(b) GDPR, for the data of other people Art. 6(1)(f) GDPR.',
        'If you choose the operator’s model, its provider receives data from that area. The provider details on this page apply only to the operator’s model.',
      ],
    },
    {
      id: 'third-parties',
      title: 'Data of people without an account',
      paragraphs: [
        `Transactions and contracts hold names, IBANs and purposes of people who do not use ${product}. We receive them from the bank, from an imported file or through an entry. Of an invited person we store the email address, as the section "Household" describes.`,
        'The basis is Art. 6(1)(f) GDPR. The legitimate interest is that a person can keep track of their own payments and share accounts with their household.',
      ],
    },
    {
      id: 'deletion',
      title: 'Export and deletion',
      paragraphs: [
        `Under "Settings" you download your accounts and transactions as CSV and your data with your display name and your picture as JSON. The file holds no password, passkey or code. Your data stays stored until you delete it or delete your ${product} account.`,
        `With mail enabled, the mail service receives your address and the message with the confirmation link. You verify your address if needed and confirm deletion through a separate link. Without mail, a fresh sign-in is enough. You lose access on confirmation. Deletion is blocked if others would lose accounts or tax marks. ${product} ends bank consents, waits for confirmation from the bank and deletes your sign-in data, picture, saved Parqet credentials, personal financial data and conversations. Remove the integration in Parqet yourself. Files enter a deletion queue. Shared data stays for the remaining members. We keep the old account ID and timestamps to track cleanup.`,
        'If you can no longer sign in, we delete your account at your request. Backups of the database still hold deleted data until the backups expire.',
      ],
    },
    {
      id: 'api-log',
      title: 'Log of the web app and IP address',
      paragraphs: [
        'For each request the server of the web app logs the time, the method, the pattern of the path, status, size, duration and an ID of the request. This log holds no IP address, no name, no IBAN, no purpose and no amount.',
        'To protect the sign-in and the return from the bank or from Parqet against abuse, the server counts the requests per IPv4 address or per IPv6 network with a /64 prefix. For this purpose the server keeps the address or network only in memory. The basis is our legitimate interest in this protection under Art. 6(1)(f) GDPR.',
      ],
    },
    {
      id: 'cookies',
      title: 'Cookies',
      paragraphs: [
        'This website sets no cookies. The server of the web app sets "__Host-cashflut_account", which keeps you signed in, and "__Host-cashflut_csrf", which prevents forged requests from other websites. Both last until you sign out or the session ends.',
        'For a sign-in or a confirmation the server sets more cookies, which last 5 minutes: "__Host-cashflut_oidc" matches the answer of the sign-in service to your browser, "__Host-cashflut_name" holds the name that the service gives until the sign-in is complete, and "__Host-cashflut_passkey" belongs to a sign-in with a passkey.',
        'The web app sets "sidebar_state" only when you collapse or expand the sidebar on a wide screen. It remembers whether the sidebar is open and lasts 7 days.',
        'The documentation sets a cookie only when you make a choice in the API reference: "duxt-request-sample" remembers the programming language of the examples and "duxt-request-body-view" the view of the input. Both last 1 year.',
        'The cookies are necessary for the functions you call up (Section 25(2) no. 2 TDDDG). You can delete them in the settings of your browser.',
      ],
    },
  ],
}

/** What the browser stores for the web app, for its notifications once push is on, and for the documentation. */
export const browserStorage: Record<LegalLocale, { app: string; push: string; docs: string }> = {
  'de-DE': {
    app: 'Die Web-App setzt außerdem die Cookies, die im Abschnitt „Cookies“ stehen. Anders als diese Website sendet sie die Sprache, in der Sie sie benutzen, an unseren Server, wenn Sie eine Bank verbinden, damit Sie danach zur richtigen Seite zurückkehren. Im Sitzungsspeicher merkt sich Ihr Browser unter „cashflut-return-locale“ die Sprache und bis zur Rückkehr vom Anmeldedienst, welche Anmeldung oder Änderung Sie begonnen haben. Der Sitzungsspeicher wird gelöscht, wenn Sie den Tab schließen.',
    push: 'Wenn Sie in der Web-App Mitteilungen einschalten, speichert Ihr Browser unter „cashflut-push-subscription“ die Kennung dieses Geräts, die Kennung Ihres Kontos und die Sprache. Die Sprache senden wir dabei an unseren Server, damit die Mitteilungen in ihr kommen. Außerdem richtet Ihr Browser einen Service Worker ein, der die Mitteilungen anzeigt und keine Bankdaten speichert. Wenn Sie die Mitteilungen ausschalten oder sich abmelden, löscht die App den Eintrag, sobald der Server die Löschung bestätigt oder die Kennung nicht kennt. Schlägt die Anfrage fehl, bleibt der Eintrag für einen erneuten Versuch gespeichert.',
    docs: 'Die Dokumentation legt eigene Einträge im lokalen Speicher an. Schon beim ersten Aufruf speichert Ihr Browser unter „nuxt-color-mode“ die Farbdarstellung, unter „duxt:recent-pages“ die Adressen und Titel der letzten 5 Seiten, die Sie dort gelesen haben, und unter „duxt:announcements“ die Hinweise, die Sie geschlossen haben. Wenn Sie die Suche öffnen oder die Sprache wechseln, speichert Ihr Browser den Inhalt der Dokumentation für die Suche unter Schlüsseln, die mit „content_“ beginnen. Die Suche läuft in Ihrem Browser, und Ihre Suchbegriffe werden nicht an unseren Server gesendet. Die Einträge bleiben gespeichert, bis Sie sie in den Einstellungen Ihres Browsers löschen.',
  },
  'en-US': {
    app: 'The web app also sets the cookies named in the section "Cookies". Unlike this website, it sends the language in which you use it to our server when you connect a bank, so that you return to the right page afterwards. In the session storage, your browser keeps the language under "cashflut-return-locale" and, until you return from the sign-in service, which sign-in or change you started. The browser deletes the session storage when you close the tab.',
    push: 'If you switch on notifications in the web app, your browser stores the ID of this device, the ID of your account and the language under "cashflut-push-subscription". We send the language to our server so that the notifications come in it. Your browser also sets up a service worker, which shows the notifications and stores no bank data. When you switch notifications off or sign out, the app removes the entry once the server confirms deletion or does not recognize the ID. If the request fails, the entry stays so the app can try again.',
    docs: 'The documentation creates entries of its own in the local storage. From the first visit on, your browser stores the color scheme under "nuxt-color-mode", the addresses and titles of the last 5 pages you read there under "duxt:recent-pages", and the notices you have closed under "duxt:announcements". If you open the search or change the language, your browser stores the content of the documentation for the search under keys that start with "content_". The search runs in your browser, and your search terms are not sent to our server. The entries stay stored until you delete them in the settings of your browser.',
  },
}

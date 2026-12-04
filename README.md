# Ella PSAP

<p align="center">
  <img src="docs/images/logo.svg" alt="Ella PSAP" width="120"/>
</p>

**Ella PSAP** answers the emergency calls and texts in a 4G or 5G network. It is a Public Safety Answering Point (PSAP). It receives calls over SIP from an IMS, such as Ella IMS, and texts and handset locations over SMPP from an SMSC, such as Ella SMSC.

[Get Started Now!](https://docs.ellanetworks.com/psap/tutorials/receive_your_first_emergency_text/)

## Key Features

- **Emergency calls**: answer calls  in the browser from SIP trunks over UDP, TCP or TLS, and call the caller back. No phone or softphone to install.
- **Emergency texts**: read and reply to texts sent to an emergency number, such as 911 or 112, from any SMSC over SMPP 3.4.
- **Caller location**: see the location sent with the call and the phone's own Advanced Mobile Location (AML) on a map.
- **NG9-1-1 standards**: NENA i3 incident and call identifiers, PIDF-LO locations, and incidents shared with dispatch systems as NENA EIDOs.
- **Single Sign-On**: users log in through an identity provider, such as Google, Microsoft or Okta, over OpenID Connect.
- **Secure**: users with roles, API tokens, HTTPS, SIP and SMPP over TLS, and audit events for every action on an emergency.
- **Lightweight**: a single binary with an embedded UI, API and database. Run it with Docker or Kubernetes, or from source.
- **Easy to operate**: manage it through a web interface or a RESTful API with an OpenAPI specification, and monitor it with logs, metrics (Prometheus), traces (OTel) and profiles.

## Quick Links

- [Website](https://ellanetworks.com/)
- [Documentation](https://docs.ellanetworks.com/psap/)
- [Helm Chart](charts/ella-psap)
- [Ella IMS](https://github.com/ellanetworks/ims)
- [Ella SMSC](https://github.com/ellanetworks/smsc)
- [Ella Core](https://github.com/ellanetworks/core)
- [Contributing](CONTRIBUTING.md)

## License

Ella PSAP is licensed under Business Source (BUSL-1.1). For more information, view our [License FAQ](https://ellanetworks.com/license-faq).

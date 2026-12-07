# Licensing Looptender Studio

Looptender Studio uses the [Sustainable Use License, Version 1.0](LICENSE), the same license as [looptender](https://github.com/looptender/looptender), with separate commercial agreements for uses outside that license. Connor Burgess is the licensor and project steward. This guide explains the policy; it does not add restrictions to or replace the license text.

The source is public, but the commercial-use restrictions mean this is **source-available**, not OSI-approved open source. The same rules apply to everyone, including companies that make other agent tools. There is no list of prohibited competitors.

## Everyday use and commercial products

Looptender Studio is the interface a person uses to see and run their own Looptender installation.

| Use | Under the Sustainable Use License |
| --- | --- |
| Use it personally to watch and run your own agent work | Permitted without a license fee |
| Use it inside your company for your company's own agents and work | Permitted without a license fee |
| Use your own installation while consulting or doing paid client work | Permitted as your internal business use; this does not include selling customers access to Looptender Studio |
| Inspect or modify it for a permitted use | Permitted |
| Share a fork or copy free of charge for noncommercial purposes | Permitted with the license, notices, and a prominent notice of modifications |
| Sell or commercially redistribute Looptender Studio or a modified version | Requires a separate commercial agreement |
| Ship Looptender Studio or its implementation inside a commercial product, such as an IDE, an agent host or a managed service | Requires a separate commercial agreement |
| Sell access to Looptender Studio as a hosted service | Requires a separate commercial agreement |

A working test for the area between internal use and a service: use is permitted unless you sell a product, service or module whose commercial value derives entirely or substantially from Looptender Studio's functionality. This is how the license's authors read the same text for their own software (see the sources below); it is a guide to reading this license, not an addition to it.

The distinction is how the software is used or distributed, not whether its user earns money. If a case does not clearly fit the license, request terms before shipping it.

For commercial terms, email Seatbelt Labs at [connor@seatbeltlabs.com](mailto:connor@seatbeltlabs.com) or open a [licensing inquiry](https://github.com/looptender/looptender-studio/issues/new?title=Commercial%20licensing%20inquiry) requesting a private contact. Keep confidential business details out of public issues. An inquiry does not grant permission.

## Open boundary pledge

Looptender Studio is served by the local Looptender runtime, beside authenticated agent tools. Users and security teams need to inspect what runs with their credentials and process authority:

- **Local software stays source-available and reproducibly built.** Anything that runs locally with access to credentials, prompts, repositories or process control stays source-available and reproducibly built, and is never obfuscated.
- **No moving existing public features behind a paywall.** Public features of Looptender Studio stay public.
- **Commercial layers stay outside the safety boundary.** Future paid offerings (such as signed desktop apps, a hosted relay or team features) sit outside the local runtime or talk to it only through public interfaces, and cannot bypass its person-only checks.

## Licensing FAQ

These answers explain how the project reads the [Sustainable Use License, Version 1.0](LICENSE). They clarify policy without altering or replacing the governing license text.

- **Personal use:** Permitted without a fee for your own agent work, including inspecting or modifying the source for that use.
- **Internal company use:** Permitted without a fee inside your company or organization for your company's own agents and internal work.
- **Consulting and contractor work:** Permitted as internal business use when you run your own installation while doing paid client work. This does not permit selling customers access to Looptender Studio, distributing a branded copy to clients as a commercial product, or operating it as a hosted service for third parties.
- **Commercial / OEM agreement required:** Embedding or bundling Looptender Studio (or its implementation) inside a commercial product such as an IDE, agent host or platform, commercially redistributing modified or unmodified versions, or offering hosted resale or managed third-party access requires a separate commercial or OEM agreement with the licensor (Connor Burgess / Seatbelt Labs).
- **Commercial and OEM inquiries:** Contact Seatbelt Labs at [connor@seatbeltlabs.com](mailto:connor@seatbeltlabs.com).

## Third-party material

Third-party dependencies, assets and license documents retain their own terms; the project license does not relicense them. The terms of third-party software that ships in a build are reproduced in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).

## Future versions

The licensor may offer future versions of Looptender Studio under different terms, and may offer separate terms to a particular person or company. A version that has already been published keeps the terms it was published under for anyone who received it.

## Contributions

New contributions follow [CONTRIBUTING.md](CONTRIBUTING.md) and the [contributor agreement](CONTRIBUTOR_LICENSE_AGREEMENT.md). Contributors retain copyright and give the steward permission to license their contributions under other terms, including commercial terms. The agreement applies only when accepted and is not retroactive.

## Sources of the standard terms

- The Sustainable Use License body is reproduced unchanged from [n8n's license](https://github.com/n8n-io/n8n/blob/01bd57cddf11e8173b16adce1b22a8eb94598672/LICENSE.md#sustainable-use-license). n8n-specific enterprise and branch exclusions are not part of this project's policy.
- The working test for a product whose value derives from the software is the reading n8n publishes for the same license text in its [license FAQ](https://docs.n8n.io/n8n-community-license/community-license/license-faq). n8n's examples and its rules about its own product are not part of this project's policy.
- The short contributor agreement follows the [Indie Open Source Tiny CLA](https://github.com/indieopensource/tiny-cla/blob/v1.0.0/cla.md), with Connor Burgess named as steward.

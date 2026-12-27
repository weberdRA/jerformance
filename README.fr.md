# Jerformance

**Gardez un ordinateur réactif pendant que les agents IA travaillent.**

Créé par Erdem Koçak, Weberd Agency, [weberd.net](https://weberd.net)

[English](README.md) · [Türkçe](README.tr.md) · Français · [Español](README.es.md) · [中文](README.zh.md)

Vous travaillez dans Photoshop. Deux agents de programmation lancent en même temps une compilation et des tests de navigateur, et l'ordinateur ne répond plus. Jerformance place les commandes lourdes de tous vos agents dans une seule file d'attente et les démarre quand la machine a de la place. Les commandes légères comme `git status` n'attendent pas.

## Installation

Windows, dans PowerShell :

```powershell
irm https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.ps1 | iex
```

macOS et Linux :

```sh
curl -fsSL https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.sh | sh
```

Le script télécharge le programme depuis la page des versions de ce dépôt, vérifie sa somme SHA-256 et configure les outils trouvés. Il ajoute aussi un skill `jerformance` pour Claude Code, Codex et Gemini CLI. Aucun droit d'administrateur n'est nécessaire. Le programme n'est pas encore signé, Windows peut donc afficher un avertissement.

Redémarrez ensuite les sessions ouvertes. **Codex demande d'approuver les nouveaux hooks :** tapez une fois `/hooks` dans Codex.

## Utilisation

Tout est automatique. Si vous voulez regarder :

```text
jerformance status        charge et capacité
jerformance queue         tâches en cours et en attente, avec la raison
jerformance profile eco   moins de travail en parallèle (balanced, performance)
jerformance doctor        vérifier l'installation
jerformance run -- npm run build
jerformance uninstall --all --purge
```

Si la commande est introuvable, utilisez `~/.jerformance/bin/jerformance`.

## À savoir

- Claude Code a été confirmé dans une session réelle sous Windows. **Les autres outils n'ont été testés qu'avec des événements d'exemple.**
- Jerformance n'arrête aucun programme en cours, ne touche ni aux ventilateurs, ni au BIOS, ni aux réglages d'alimentation, et n'approuve aucune demande d'autorisation.
- Il ne contrôle pas le travail dans le cloud et ne peut pas promettre qu'un ordinateur ne se bloquera jamais.
- Il coûte du temps : dans notre mesure limitée par le processeur, six tâches lourdes ont pris deux fois plus de temps au total, tandis que le pire délai d'une petite tâche au premier plan est passé de 2 067 ms à 4 ms (un seul ordinateur portable). Voir [docs/benchmarks.md](docs/benchmarks.md).
- Aucune télémétrie. Les commandes et le code ne sont jamais écrits sur le disque.

Tableau des outils : [docs/compatibility.md](docs/compatibility.md). Documentation complète : [README en anglais](README.md). Licence : [MIT](LICENSE).

# Pull Request Guidelines / PR 合并规范

## 简体中文

所有 PR 应当以解决实际问题、完善现有能力为目标，而不是单纯增加功能或引入新技术。

- **功能完整性：** PR 合并后应当能够直接进入待发布阶段。允许分阶段提交，但每个阶段都应当完整可用。
- **功能必要性：** 考虑该功能是否属于论坛框架应该提供的通用能力，以及是否需要支持配置和关闭。
- **通用性：** 可以根据功能需求划分目标用户群体，但不应根据语言划分用户群体或硬编码特定语言。
- **前后端完整性：** 前端功能存在但接口不可用，或接口存在但没有实际使用场景，都不能视为完整功能。
- **稳定性：** 后台任务、常驻服务及并发逻辑需要充分考虑 OOM、Panic、资源泄漏、异常恢复等问题，并进行充分的代码审查（CR）。
- **兼容性：** 新功能不应破坏、覆盖或削弱现有功能，同时需要考虑历史数据、配置及升级兼容性。
- **性能与资源：** 新增功能需要考虑性能影响、资源占用、部署成本及长期维护成本。关键改动应提供必要的测试数据。
- **复杂度控制：** 避免不必要的依赖、重复实现、过度设计及与当前需求无关的重构。
- **可维护性：** 代码应当清晰易懂，必要的测试、配置说明和文档应随功能一同提交。

技术上的先进性不等于工程上的合理性，局部能力的提升也不等于整个系统的进步。

GooseForum 始终以高性能、低资源占用、简单部署和长期可维护性为核心设计原则。

---

## English

All pull requests should aim to solve practical problems and improve existing capabilities, rather than merely introduce new features or technologies.

- **Completeness:** A PR should be release-ready after merging. Incremental contributions are welcome, but each stage must be independently functional.
- **Necessity:** Consider whether the feature belongs in a general-purpose forum framework and whether it should be configurable or optional.
- **Universality:** Features may target users with specific functional needs, but should not discriminate based on language or hardcode language-specific behavior.
- **Frontend and Backend Integration:** A frontend feature without a working API, or an API without a practical use case, is not considered complete.
- **Stability:** Background tasks, persistent services, and concurrent operations must address OOM, panics, resource leaks, and failure recovery, with thorough code review.
- **Compatibility:** New features must not break, override, or degrade existing functionality. Existing data, configurations, and upgrade paths must be considered.
- **Performance and Resources:** Consider performance impact, resource consumption, deployment costs, and long-term maintenance costs. Critical changes should include relevant test results.
- **Complexity Control:** Avoid unnecessary dependencies, duplicate implementations, overengineering, and unrelated refactoring.
- **Maintainability:** Code should be clear and understandable, accompanied by necessary tests, configuration instructions, and documentation.

Technical advancement does not necessarily imply engineering soundness. Improving an individual capability does not necessarily improve the system as a whole.

GooseForum prioritizes high performance, low resource consumption, simple deployment, and long-term maintainability.

---

## Français

Toute pull request doit viser à résoudre des problèmes concrets et à améliorer les fonctionnalités existantes, plutôt qu'à simplement introduire de nouvelles fonctionnalités ou technologies.

- **Complétude :** Une PR doit pouvoir être publiée après sa fusion. Les contributions progressives sont acceptées, mais chaque étape doit être fonctionnelle de manière autonome.
- **Nécessité :** Il convient de déterminer si la fonctionnalité relève d'un framework de forum généraliste et si elle doit être configurable ou désactivable.
- **Universalité :** Les fonctionnalités peuvent répondre aux besoins spécifiques de certains utilisateurs, mais ne doivent pas établir de distinction fondée sur la langue ni intégrer de comportements linguistiques codés en dur.
- **Intégration frontend et backend :** Une fonctionnalité frontend sans API opérationnelle, ou une API sans cas d'utilisation concret, ne peut être considérée comme complète.
- **Stabilité :** Les tâches en arrière-plan, les services persistants et les opérations concurrentes doivent prendre en compte les erreurs OOM, les panics, les fuites de ressources et la récupération après incident. Une revue approfondie du code est nécessaire.
- **Compatibilité :** Les nouvelles fonctionnalités ne doivent pas compromettre, remplacer ou dégrader les fonctionnalités existantes. Les données, les configurations et les procédures de mise à niveau doivent être prises en compte.
- **Performance et ressources :** Il faut tenir compte des performances, de la consommation de ressources, des coûts de déploiement et de maintenance à long terme. Les modifications critiques doivent être accompagnées de résultats de tests pertinents.
- **Maîtrise de la complexité :** Éviter les dépendances inutiles, les implémentations redondantes, la surconception et les refactorisations sans rapport avec le besoin initial.
- **Maintenabilité :** Le code doit être clair et compréhensible, accompagné des tests, des instructions de configuration et de la documentation nécessaires.

 Une avancée technique ne garantit pas la pertinence d'un choix d'ingénierie. L'amélioration d'une fonctionnalité isolée ne constitue pas nécessairement une amélioration du système dans son ensemble.

GooseForum privilégie les hautes performances, une faible consommation de ressources, la simplicité de déploiement et la maintenabilité à long terme.

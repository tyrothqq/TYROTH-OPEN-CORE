// GUI fixture only: no service/registry/network operations, no production key,
// no runtime bypass in the shipped app. This executable is never installed.
#include <QGuiApplication>
#include <QQuickWindow>
#include <QSGRendererInterface>
#include <QtTest/QTest>
#include <QQuickItem>
#include <QElapsedTimer>
#include <QPointer>
#include <QQuickStyle>
#include <QQmlApplicationEngine>
#include <QQmlContext>
#include <QQmlError>
#include <QImageReader>
#include <QPixmapCache>
#include <QResource>
#include <QFontDatabase>
#include <QDir>
#include <QEventLoop>
#include <QTimer>
#include <QVariantMap>
#include <QDebug>
#include <cstdio>
#include <cstdlib>

// Windows release Qt may otherwise route diagnostics only to OutputDebugString.
static void printDiagnostic(QtMsgType, const QMessageLogContext&, const QString& message) {
    const auto utf8=message.toUtf8();
    std::fprintf(stderr,"%s\n",utf8.constData());
    std::fflush(stderr);
}

class FixtureClient final : public QObject {
    Q_OBJECT
    Q_PROPERTY(QVariantMap data READ data NOTIFY changed)
    Q_PROPERTY(QVariantMap accountState READ accountState NOTIFY accountChanged)
    Q_PROPERTY(bool accountLive READ accountLive CONSTANT)
    Q_PROPERTY(bool accountPilot READ accountPilot CONSTANT)
public:
    QVariantMap state, account;
    bool pilot=false;
    int recoveryCopies=0;
    QVariantMap accountState() const {return account;}
    bool accountLive() const {return pilot;}
    bool accountPilot() const {return pilot;}
    Q_INVOKABLE void openAccount(){
        account=pilot?QVariantMap{{"error",7}}:QVariantMap{{"phase",4},{"account",QStringLiteral("0000111122223333")}};
        emit accountChanged();
    }
    Q_INVOKABLE void closeAccount(){account.clear();emit accountChanged();}
    Q_INVOKABLE void hideAccountKey(){account.remove("recovery");emit accountChanged();}
    Q_INVOKABLE void accountAction(QString operation,QString first={},QString second={}){
        Q_UNUSED(first); Q_UNUSED(second);
        if(operation==QStringLiteral("reveal")){
            account["recovery"]=QString(43,QLatin1Char('x'));emit accountChanged();
        }
    }
    Q_INVOKABLE bool copyAccountRecovery(){
        if(account.value("recovery").toString().size()!=43)return false;
        ++recoveryCopies;return true;
    }
    int inspectionCount=0,dpiCalls=0,onionCalls=0,ipCalls=0;
    QVariantMap data() const {return state;}
    Q_INVOKABLE void inspect() {++inspectionCount;}
    Q_INVOKABLE void toggle() {}
    Q_INVOKABLE void verifyIp() {++ipCalls;}
    Q_INVOKABLE void setting(QString,bool) {}
    Q_INVOKABLE void activate(QString) {}
    Q_INVOKABLE void health() {}
    Q_INVOKABLE void forget() {}
    Q_INVOKABLE void networkTool(QString name,bool enabled) {
        if(name==QStringLiteral("onion")){++onionCalls;state["onionWanted"]=enabled;emit changed();return;}
        if(name!=QStringLiteral("dpi"))return;
        ++dpiCalls;
        for(const auto* key:{"toolMode","desiredTools"}){
            const auto mode=state.value(key).toUInt();
            state[key]=enabled?(mode|4u):(mode&~4u);
        }
        state["dpiAttached"]=enabled;emit changed();
    }
    Q_INVOKABLE void guard(bool) {}
signals:
    void changed();
    void accountChanged();
};

// Status-only fixture: does not contact the update service or install software.
class FixtureUpdates final : public QObject {
    Q_OBJECT
    Q_PROPERTY(QString status READ status NOTIFY changed)
    Q_PROPERTY(QString version READ version CONSTANT)
    Q_PROPERTY(QString notesTr READ turkishNotes CONSTANT)
    Q_PROPERTY(QString notesEn READ englishNotes CONSTANT)
    Q_PROPERTY(bool busy READ busy NOTIFY changed)
    Q_PROPERTY(bool available READ available NOTIFY changed)
    Q_PROPERTY(bool downloaded READ downloaded NOTIFY changed)
public:
    QString status() const { return state; }
    QString version() const { return QStringLiteral("1.4.1"); }
    QString turkishNotes() const { return QStringLiteral("Güvenlik denemesi"); }
    QString englishNotes() const { return QStringLiteral("Security fixture"); }
    bool busy() const { return state==QStringLiteral("downloading") || state==QStringLiteral("checking"); }
    bool available() const { return state==QStringLiteral("available") || busy() || downloaded(); }
    bool downloaded() const { return state==QStringLiteral("downloaded"); }
    void setStatus(const QString& value) { state=value;emit changed(); }
    Q_INVOKABLE void check(bool manual=false) { Q_UNUSED(manual); }
    Q_INVOKABLE void download() {}
    Q_INVOKABLE void install() {}
signals:
    void changed();
    void offeredUpdate();
private:
    QString state=QStringLiteral("idle");
};

static void drain(int milliseconds=25) {
    QEventLoop loop;
    QTimer::singleShot(milliseconds,&loop,&QEventLoop::quit);
    loop.exec();
}

// Offscreen Material popup transitions are asynchronous. Poll real state
// within a bounded deadline instead of assuming 150 ms is sufficient.
template<class Predicate>
static bool waitUntil(Predicate condition, int milliseconds=5000) {
    QElapsedTimer elapsed;
    elapsed.start();
    while(!condition() && elapsed.elapsed()<milliseconds) drain();
    return condition();
}

static QObject* loadedPopup(QObject* loader) {
    return loader ? loader->property("item").value<QObject*>() : nullptr;
}

static QQuickItem* visualFind(QQuickItem* item,const QString& name) {
    if(!item)return nullptr;
    if(item->objectName()==name)return item;
    for(auto* child:item->childItems())if(auto* found=visualFind(child,name))return found;
    return nullptr;
}

static bool hoverPixels(QQuickWindow* window,bool frameless){
    auto* logo=visualFind(window->contentItem(),"dashboardLogo");
    auto* header=visualFind(window->contentItem(),"dashboardHeader");
    if(!logo||!header){qCritical()<<"Header items missing";return false;}
    auto move=[&](QPointF p){
        QTest::mouseMove(window,p.toPoint());
        window->update();drain(100);
    };
    auto shot=[&]{return window->grabWindow().convertToFormat(QImage::Format_ARGB32);};
    auto bounds=[&](QQuickItem* item,qreal scale){
        QRectF r=item->mapRectToScene(item->boundingRect());
        return QRectF(r.topLeft()*scale,r.size()*scale).toAlignedRect();
    };
    move({1,1});
    auto initial=shot();
    if(initial.isNull()){qCritical()<<"No rendered image";return false;}
    const qreal scale=static_cast<qreal>(initial.width())/window->width();
    const QRect strip=QRect(0,0,initial.width(),bounds(header,scale).bottom()+4).intersected(initial.rect());
    move(logo->mapToScene(logo->boundingRect().center()));
    if(initial.copy(strip)!=shot().copy(strip)){qCritical()<<"Decorative logo hover changed header pixels";return false;}
    for(auto name:{"securityShortcut","settingsShortcut","moreShortcut","accountShortcut","exitIpButton"}){
        auto* button=visualFind(window->contentItem(),name);
        if(!button||!button->clip()){qCritical()<<"Missing clipped button"<<name;return false;}
        const auto rect=bounds(button,scale);
        const auto region=(button->parentItem()==header?strip:rect.adjusted(-12,-5,12,5)).intersected(initial.rect());
        move({1,1});auto before=shot();
        move(button->mapToScene(button->boundingRect().center()));
        for(bool keyboard:{false,true}){
            if(keyboard){move({1,1});button->forceActiveFocus(Qt::TabFocusReason);window->update();drain(100);}
            if(!(keyboard?button->property("visualFocus"):button->property("hovered")).toBool()){
                qCritical()<<"Missing focus/hover"<<name<<keyboard<<rect<<window->size()<<window->isActive();return false;
            }
            auto after=shot();
            if(after.size()!=before.size()||after.copy(rect)==before.copy(rect)){qCritical()<<"Missing control paint"<<name<<keyboard;return false;}
            for(int y=region.top();y<=region.bottom();++y)
                for(int x=region.left();x<=region.right();++x)
                    if(!rect.contains(x,y)&&before.pixel(x,y)!=after.pixel(x,y)){
                        qCritical()<<"Paint outside control"<<name<<x<<y;return false;
                    }
            const auto directory=qEnvironmentVariable("TYROTH_FIXTURE_IMAGES");
            if(!directory.isEmpty()&&!keyboard&&button->objectName()=="accountShortcut"&&
               !after.save(QDir(directory).filePath(frameless?"frameless-hover.png":"native-header-hover.png")))return false;
        }
        header->forceActiveFocus(Qt::OtherFocusReason);move({1,1});
    }
    return true;
}

static bool containsRipple(QQuickItem* item){
    if(QString::fromLatin1(item->metaObject()->className()).contains("MaterialRipple"))return true;
    for(auto* child:item->childItems())if(containsRipple(child))return true;
    return false;
}

static bool boundedPaint(QQuickWindow* window,QQuickItem* control){
    if(!control||!control->isVisible()||!control->clip()||containsRipple(control)){
        qCritical()<<"Missing bounded control or unexpected ripple"<<control;
        return false;
    }
    const auto move=[&](QPointF p){
        QTest::mouseMove(window,p.toPoint());
        window->update();drain(300);
    };
    const auto snapshot=[&]{return window->grabWindow().convertToFormat(QImage::Format_ARGB32);};
    move({1,1});
    const auto before=snapshot();
    const auto logical=control->mapRectToScene(control->boundingRect());
    if(before.isNull()||!QRectF(QPointF(),QSizeF(window->size())).contains(logical.center())){
        qCritical()<<"Control outside the captured fixture"<<control->objectName()<<logical<<window->size();
        return false;
    }
    const qreal scale=static_cast<qreal>(before.width())/window->width();
    const auto rect=QRectF(logical.topLeft()*scale,logical.size()*scale).toAlignedRect();
    const QRect corner(0,0,qRound(140*scale),qRound(125*scale));
    for(bool key:{false,true}){
        if(key){
            move({1,1});
            control->forceActiveFocus(Qt::TabFocusReason);
            window->update();drain(300);
        }else move(logical.center());
        const auto after=snapshot();
        if(!control->property(key?"visualFocus":"hovered").toBool()||
           after.size()!=before.size()||after.copy(rect)==before.copy(rect)){
            qCritical()<<"Control feedback absent"<<control->objectName()<<key<<logical
                       <<control->hasActiveFocus()<<control->property("visualFocus")<<(after.copy(rect)==before.copy(rect));
            return false;
        }
        for(const auto& region:{corner.intersected(before.rect()),rect.adjusted(-10,-10,10,10).intersected(before.rect())})
            for(int y=region.top();y<=region.bottom();++y)
                for(int x=region.left();x<=region.right();++x)
                    if(!rect.contains(x,y)&&before.pixel(x,y)!=after.pixel(x,y)){
                        qCritical()<<"Feedback outside control"<<control->objectName()<<key<<x<<y;
                        return false;
                    }
    }
    control->forceActiveFocus(Qt::OtherFocusReason);
    return true;
}

static bool recoveryAndSwitchPixels(QQuickWindow* window){
    auto* viewport=visualFind(window->contentItem(),"dashboardViewport");
    if(!viewport){qCritical()<<"Missing dashboard viewport";return false;}
    auto* flick=viewport->property("contentItem").value<QQuickItem*>();
    if(!flick){qCritical()<<"Missing dashboard flickable";return false;}
    for(const auto* name:{"dnsToolSwitch","adsToolSwitch","dpiToolSwitch","onionToolSwitch"}){
        auto* control=visualFind(window->contentItem(),QString::fromLatin1(name));
        if(!control){qCritical()<<"Missing dashboard control"<<name;return false;}
        const auto offset=flick->property("contentY").toReal();
        const auto target=control->mapToScene(control->boundingRect().center()).y();
        const auto limit=qMax(0.,flick->property("contentHeight").toReal()-flick->height());
        flick->setProperty("contentY",qBound(0.,offset+target-window->height()/2.,limit));
        flick->forceActiveFocus(Qt::OtherFocusReason);
        drain(350);
        if(!boundedPaint(window,control))return false;
    }
    auto* header=visualFind(window->contentItem(),"dashboardHeader");
    flick->setProperty("contentY",0.);
    if(!header){qCritical()<<"Missing dashboard header";return false;}
    header->forceActiveFocus(Qt::OtherFocusReason);
    drain(350);
    auto* shortcut=visualFind(header,"accountShortcut");
    auto* loader=window->findChild<QObject*>("accountLoader");
    const auto opened=[&]{
        window->update();
        window->grabWindow();
        auto* popup=loadedPopup(loader);
        return popup&&popup->property("opened").toBool();
    };
    if(!shortcut||!loader||!QMetaObject::invokeMethod(shortcut,"clicked")||!waitUntil(opened)){
        auto* popup=loadedPopup(loader);
        qCritical()<<"Account popup did not open"<<shortcut<<loader<<popup
                   <<(popup?popup->property("visible"):QVariant())<<window->isExposed();
        return false;
    }
    auto* popup=loadedPopup(loader);
    auto* footer=popup->property("footer").value<QQuickItem*>();
    auto* close=visualFind(footer,"dialogAcceptButton");
    auto* content=popup->property("contentItem").value<QQuickItem*>();
    if(!content||containsRipple(content)){qCritical()<<"Unexpected account content";return false;}
    content->forceActiveFocus(Qt::OtherFocusReason);
    if(!boundedPaint(window,close))return false;
    close->forceActiveFocus(Qt::TabFocusReason);
    QTest::keyClick(window,Qt::Key_Space);
    if(!waitUntil([&]{window->update();window->grabWindow();return !loadedPopup(loader);})){
        qCritical()<<"Space did not close the account popup"<<window->activeFocusItem()<<window->isActive();
        return false;
    }
    return true;
}

static bool windowLifecycle(bool measure){
    FixtureClient mock;
    FixtureUpdates updates;
    mock.state={{"activated",true},{"ready",true},{"state","stopped"}};
    const auto baseline=qEnvironmentVariable("TYROTH_BASELINE_RCC");
    if(!baseline.isEmpty()&&!QResource::registerResource(baseline,"/baseline"))return false;
    const auto url=QUrl(baseline.isEmpty()?"qrc:/ui/Main.qml":"qrc:/baseline/ui/Main.qml");
    for(int round=0;round<(measure?24:4);++round){
        QElapsedTimer elapsed;elapsed.start();
        auto engine=std::make_unique<QQmlApplicationEngine>();
        engine->rootContext()->setContextProperty("vpn",&mock);
        engine->rootContext()->setContextProperty("updates",&updates);
        engine->rootContext()->setContextProperty("publisherStatus",0);
        engine->load(url);
        if(engine->rootObjects().size()!=1)return false;
        QPointer<QQuickWindow> window=qobject_cast<QQuickWindow*>(engine->rootObjects().first());
        if(!window)return false;
        window->setPersistentGraphics(false);
        window->setPersistentSceneGraph(false);
        window->showNormal();
        drain(150);
        if(window->grabWindow().isNull())return false;
        const auto open=elapsed.elapsed();
        if(!measure){
            auto* menuLoader=window->findChild<QObject*>("moreLoader");
            auto* more=visualFind(window->contentItem(),"moreShortcut");
            if(!menuLoader||!more||loadedPopup(menuLoader)||
               !QMetaObject::invokeMethod(more,"clicked")||
               !waitUntil([&]{auto* menu=loadedPopup(menuLoader);return menu&&menu->property("opened").toBool();}))
                return false;
            auto* menu=loadedPopup(menuLoader);
            if(menu->property("count").toInt()!=4||!QMetaObject::invokeMethod(menu,"close")||
               !waitUntil([&]{return !loadedPopup(menuLoader);}))
                return false;
        }
        if(measure&&(round==0||round==23)){
            std::printf("window,%d,%lld\n",round,static_cast<long long>(open));std::fflush(stdout);
            drain(6500);
        }
        if(round%2)window->showMinimized();else window->close();
        if(window->visibility()!=QWindow::Minimized&&window->isVisible())return false;
        window->releaseResources();
        if(baseline.isEmpty())window->destroy();
        engine.reset();
        QPixmapCache::clear();
        if(window||!QGuiApplication::topLevelWindows().isEmpty())return false;
        if(measure&&(round==0||round==23)){
            std::printf("tray,%d,%lld\n",round,static_cast<long long>(open));std::fflush(stdout);
            drain(6500);
        }
    }
    return true;
}

int main(int argc,char** argv) {
    qInstallMessageHandler(printDiagnostic);
    std::fprintf(stderr,"Starting isolated Windows Qt UI fixture\n");
    std::fflush(stderr);
    QGuiApplication app(argc,argv);
    app.setQuitOnLastWindowClosed(false);
    if(QGuiApplication::platformName()=="offscreen"){
        const auto font=QDir(qEnvironmentVariable("WINDIR")).filePath("Fonts/segoeui.ttf");
        const int fontId=QFontDatabase::addApplicationFont(font);
        const auto families=QFontDatabase::applicationFontFamilies(fontId);
        if(!families.isEmpty())app.setFont(QFont(families.first()));
    }
    QQuickWindow::setDefaultAlphaBuffer(true);
    QQuickStyle::setStyle(QStringLiteral("Material"));
    if(app.arguments().contains("--lifecycle")||app.arguments().contains("--measure"))
        return windowLifecycle(app.arguments().contains("--measure"))?0:17;
    QDir icons(QStringLiteral(":/icons"));
    const auto entries=icons.entryList({QStringLiteral("*.svg")},QDir::Files);
    if(entries.size()<10){qCritical()<<"Icon resources missing";return 1;}
    for(const auto& name:entries){
        QImageReader reader(icons.filePath(name));
        if(reader.read().isNull()){qCritical()<<"Icon decoding failed"<<name<<reader.errorString();return 2;}
    }
    for(bool english:{false,true}){
        FixtureClient mock;
        FixtureUpdates mockUpdates;
        mock.state={{"english",english},{"activated",true},{"ready",true},{"state",QStringLiteral("stopped")},
                    {"running",false},{"toolMode",7},{"desiredTools",7},{"dnsHealthy",true},{"dpiAttached",true},{"dpiConflict",false},{"dpiError",false},
                    {"blocked",11},{"guardState",1},{"adminBusy",false},
                    {"serverEndpoint",QStringLiteral("192.0.2.1  ·  UDP 51820")},
                    {"serverNetwork",QStringLiteral("TYROTH VPN  ·  192.0.2.0/24")}};
        bool fatal=false;
        QQmlApplicationEngine engine;
        QObject::connect(&engine,&QQmlEngine::warnings,&app,[&](const QList<QQmlError>& warnings){
            for(const auto& e:warnings){
                qWarning().noquote()<<e.toString();
                const auto msg=e.description();
                if(msg.contains("is not a type",Qt::CaseInsensitive) ||
                   msg.contains("Cannot assign",Qt::CaseInsensitive) ||
                   msg.contains("Unable to assign",Qt::CaseInsensitive) ||
                   msg.contains("Cannot override",Qt::CaseInsensitive) ||
                   msg.contains("read-only property",Qt::CaseInsensitive) ||
                   msg.contains("Invalid property assignment",Qt::CaseInsensitive) ||
                   msg.contains("is not installed",Qt::CaseInsensitive) ||
                   msg.contains("Type LineIcon unavailable",Qt::CaseInsensitive) ||
                   msg.contains("Cannot open",Qt::CaseInsensitive) ||
                   msg.contains("Error decoding",Qt::CaseInsensitive)) fatal=true;
            }
        });
        engine.rootContext()->setContextProperty("vpn",&mock);
        engine.rootContext()->setContextProperty("updates",&mockUpdates);
        engine.rootContext()->setContextProperty("publisherStatus",0);
        engine.load(QUrl(QStringLiteral("qrc:/ui/Main.qml")));
        if(engine.rootObjects().size()!=1 || fatal){qCritical()<<"Main QML creation failed";return 3;}
        auto* window=qobject_cast<QQuickWindow*>(engine.rootObjects().first());
        if(!window){qCritical()<<"Expected a main window";return 4;}
        window->setTitle(QStringLiteral("TYROTH VPN · Local UI fixture"));
        const bool frameless=english!=app.arguments().contains("--flip-frames");
        if(frameless){
            window->setFlag(Qt::FramelessWindowHint,true);
            window->setColor(QColor(11,19,25,230));
        }
        window->show();
        drain(150);
        qInfo()<<"Main window loaded, language"<<(english?"EN":"TR");
        if(!hoverPixels(window,frameless)||!recoveryAndSwitchPixels(window)){qCritical()<<"Hover/focus regression";return 16;}
        qInfo()<<"Hover/focus pixel check passed"<<QGuiApplication::platformName()
               <<window->rendererInterface()->graphicsApi()<<"frameless"<<window->flags().testFlag(Qt::FramelessWindowHint);
        if(app.arguments().contains("--hover-only")){window->hide();continue;}
        auto* notice=window->findChild<QObject*>(QStringLiteral("dnsPathNotice"));
        if(!notice && window->contentItem())notice=window->contentItem()->findChild<QObject*>(QStringLiteral("dnsPathNotice"));
        if(!notice || notice->property("visible").toBool()){qCritical()<<"Verified DNS notice incorrect";return 9;}
        mock.state["dnsHealthy"]=false;
        mock.state["dnsChecking"]=true;
        emit mock.changed();
        drain(100);
        if(!notice->property("visible").toBool() || !notice->property("text").toString().contains(english?QStringLiteral("Verifying"):QStringLiteral("doğrulanıyor"))){
            qCritical()<<"DNS pending notice incorrect";return 9;
        }
        mock.state["dnsChecking"]=false;
        emit mock.changed();
        drain(100);
        if(!notice->property("visible").toBool() || !notice->property("text").toString().contains(english?QStringLiteral("unverified"):QStringLiteral("doğrulanamadı"))){
            qCritical()<<"DNS unverified warning incorrect";return 9;
        }
        mock.state["dnsHealthy"]=true;
        emit mock.changed();
        drain(100);
        auto* dpiSwitch=window->property("dpiControl").value<QQuickItem*>();
        if(!dpiSwitch)dpiSwitch=visualFind(window->contentItem(),QStringLiteral("dpiToolSwitch"));
        QObject* dpiNotice=window->findChild<QObject*>(QStringLiteral("dpiPathNotice"));
        if(!dpiNotice)dpiNotice=visualFind(window->contentItem(),QStringLiteral("dpiPathNotice"));
        if(!dpiSwitch || !dpiNotice || dpiNotice->property("visible").toBool() || fatal){
            qCritical()<<"DPI UI fixture"<<dpiSwitch<<dpiNotice
                       <<"visible"<<(dpiNotice?dpiNotice->property("visible"):QVariant())<<"fatal"<<fatal;return 12;
        }
        if(!QMetaObject::invokeMethod(dpiSwitch,"clicked") || !waitUntil([&]{return mock.dpiCalls==1 && !(mock.state["toolMode"].toUInt()&4u);})){
            qCritical()<<"Main DPI toggle did not disable";return 12;
        }
        if(!QMetaObject::invokeMethod(dpiSwitch,"clicked") || !waitUntil([&]{return mock.dpiCalls==2 && (mock.state["toolMode"].toUInt()&4u);})){
            qCritical()<<"Main DPI toggle did not enable";return 12;
        }
        mock.state["dpiAttached"]=false;emit mock.changed();
        if(!waitUntil([&]{return dpiNotice->property("visible").toBool();})){qCritical()<<"DPI integration failure hidden";return 12;}
        mock.state["dpiAttached"]=true;emit mock.changed();
        if(!waitUntil([&]{return !dpiNotice->property("visible").toBool();}))return 12;
        // Active VPN may request a locked restart; cancellation must not toggle.
        mock.state["running"]=true;mock.state["state"]="connected";emit mock.changed();
        auto* connectionState=visualFind(window->contentItem(),QStringLiteral("connectionStateLabel"));
        if(!connectionState||!waitUntil([&]{return connectionState->property("text").toString()==(english?QStringLiteral("Connected"):QStringLiteral("Bağlandı"));})){
            qCritical()<<"Connected status label regression";return 13;
        }
        auto* onionSwitch=visualFind(window->contentItem(),QStringLiteral("onionToolSwitch"));
        auto* switchLoader=window->findChild<QObject*>(QStringLiteral("onionSwitchLoader"));
        if(!onionSwitch||!switchLoader||!onionSwitch->property("enabled").toBool()||
           !QMetaObject::invokeMethod(onionSwitch,"clicked")||
           !waitUntil([&]{auto* p=loadedPopup(switchLoader);return p&&p->property("opened").toBool();})||mock.onionCalls!=0){
            qCritical()<<"Onion transition confirmation failed";return 13;
        }
        if(!QMetaObject::invokeMethod(loadedPopup(switchLoader),"reject")||
           !waitUntil([&]{return !loadedPopup(switchLoader);})||mock.onionCalls!=0)return 13;
        if(!QMetaObject::invokeMethod(onionSwitch,"clicked")||
           !waitUntil([&]{auto* p=loadedPopup(switchLoader);return p&&p->property("opened").toBool();})||
           !QMetaObject::invokeMethod(loadedPopup(switchLoader),"accept")||
           !waitUntil([&]{return mock.onionCalls==1&&mock.state["onionWanted"].toBool()&&!loadedPopup(switchLoader);}))return 13;
        mock.state["onionPhase"]=2;emit mock.changed();
        auto* ipButton=visualFind(window->contentItem(),QStringLiteral("exitIpButton"));
        auto* ipLoader=window->findChild<QObject*>(QStringLiteral("exitIpLoader"));
        if(!ipButton||!ipLoader||!ipButton->property("text").toString().contains(english?QStringLiteral("Private exit IP"):QStringLiteral("Özel çıkış IP"))||
           !QMetaObject::invokeMethod(ipButton,"clicked")||
           !waitUntil([&]{auto* p=loadedPopup(ipLoader);return p&&p->property("opened").toBool();})||mock.ipCalls!=0)return 13;
        if(!QMetaObject::invokeMethod(loadedPopup(ipLoader),"accept")||
           !waitUntil([&]{return mock.ipCalls==1&&!loadedPopup(ipLoader);}))return 13;
        mock.state["onionWanted"]=false;
        mock.state["onionPhase"]=0;
        mock.state["external"]="192.0.2.42";
        mock.state["ipStatus"]="checking";
        emit mock.changed();
        if(!waitUntil([&]{return !ipButton->isEnabled() &&
            ipButton->property("text").toString().contains(english?QStringLiteral("Checking"):QStringLiteral("Denetleniyor"));}))return 13;
        mock.state["ipStatus"]="unverified";
        emit mock.changed();
        if(!waitUntil([&]{
            const auto text=ipButton->property("text").toString();
            return ipButton->isEnabled()&&!text.contains(QStringLiteral("192.0.2.42"))&&
                text.contains(english?QStringLiteral("Unverified"):QStringLiteral("Doğrulanamadı"));
        }))return 13;
        mock.state["ipStatus"]="verified";
        emit mock.changed();
        if(!waitUntil([&]{return ipButton->property("text").toString().contains(QStringLiteral("192.0.2.42"));}))return 13;
        mock.state.remove("external");mock.state.remove("ipStatus");
        mock.state["running"]=false;mock.state["state"]="stopped";emit mock.changed();
        auto* details=window->findChild<QObject*>(QStringLiteral("detailsLoader"));
        if(!details||!QMetaObject::invokeMethod(window,"navigate",Q_ARG(QVariant,QVariant(3)))||
           !waitUntil([&]{auto* p=loadedPopup(details);return p&&p->property("opened").toBool();}))return 13;
        auto* detailsPopup=loadedPopup(details);
        auto* chart=detailsPopup->findChild<QObject*>(QStringLiteral("trafficChartLoader"));
        if(!chart||loadedPopup(chart)||
           !QMetaObject::invokeMethod(window,"navigate",Q_ARG(QVariant,QVariant(2)))||
           !waitUntil([&]{return loadedPopup(chart)!=nullptr;})||
           !QMetaObject::invokeMethod(detailsPopup,"close")||
           !waitUntil([&]{return !loadedPopup(details);}))return 13;
        struct DialogCase { int page; const char* loaderName; const char* popupName; };
        const DialogCase cases[]={{1,"securityLoader","securityDialog"},{5,"settingsLoader","settings"}};
        for(const auto& entry:cases){
            auto* loader=window->findChild<QObject*>(QString::fromLatin1(entry.loaderName));
            if(!loader && window->contentItem())
                loader=window->contentItem()->findChild<QObject*>(QString::fromLatin1(entry.loaderName));
            if(!loader){qCritical()<<"Loader lookup failed"<<entry.loaderName;return 5;}
            for(int repetition=0;repetition<2;++repetition){
                const int inspectedBefore=mock.inspectionCount;
                if(!QMetaObject::invokeMethod(window,"navigate",Q_ARG(QVariant,QVariant(entry.page)))){
                    qCritical()<<"Navigation invocation failed"<<entry.loaderName;return 5;
                }
                const bool didOpen=waitUntil([&]{
                    auto* dialog=loadedPopup(loader);
                    return fatal || (dialog && dialog->objectName()==QString::fromLatin1(entry.popupName)
                        && dialog->property("visible").toBool()
                        && dialog->property("opened").toBool()
                        && mock.inspectionCount>inspectedBefore);
                });
                auto* dialog=loadedPopup(loader);
                if(!didOpen || !dialog || fatal){
                    qCritical()<<"Dialog creation/open failed"<<entry.loaderName
                        <<"active"<<loader->property("active")
                        <<"status"<<loader->property("status")
                        <<"item"<<dialog
                        <<"visible"<<(dialog?dialog->property("visible"):QVariant())
                        <<"opened"<<(dialog?dialog->property("opened"):QVariant())
                        <<"inspectionCount"<<mock.inspectionCount;
                    return 6;
                }
                qInfo()<<"Dialog opened"<<entry.popupName<<"iteration"<<repetition+1;
                if(entry.page==1){
                    auto* content=dialog->property("contentItem").value<QObject*>();
                    auto* status=dialog->findChild<QObject*>(QStringLiteral("standardAdShieldStatus"));
                    if(!status && content)status=content->findChild<QObject*>(QStringLiteral("standardAdShieldStatus"));
                    if(!status || !status->property("text").toString().startsWith(QStringLiteral("TYROTH AdShield ·")) ||
                       dialog->findChild<QObject*>(QStringLiteral("aiTestButton")) ||
                       (content && content->findChild<QObject*>(QStringLiteral("aiTestButton")))){
                        qCritical()<<"Standard AdShield status or retired UI regression";return 10;
                    }
                }
                if(entry.page==5){
                    auto* content=dialog->property("contentItem").value<QObject*>();
                    if(dialog->findChild<QObject*>(QStringLiteral("generalDpiSwitch")) ||
                       (content && content->findChild<QObject*>(QStringLiteral("generalDpiSwitch")))){
                        qCritical()<<"Obsolete experimental switch present";return 12;
                    }
                    auto* status=dialog->findChild<QObject*>(QStringLiteral("updateStatusNotice"));
                    if(!status && content)status=content->findChild<QObject*>(QStringLiteral("updateStatusNotice"));
                    if(!status){qCritical()<<"Update notice missing";return 11;}
                    auto* notes=dialog->findChild<QObject*>(QStringLiteral("updateNotes"));
                    if(!notes && content)notes=content->findChild<QObject*>(QStringLiteral("updateNotes"));
                    if(!notes || notes->property("text").toString()!=(english?mockUpdates.englishNotes():mockUpdates.turkishNotes())){
                        qCritical()<<"Localized release notes missing";return 11;
                    }
                    struct UpdateCase { const char* state; const char* tr; const char* en; };
                    const UpdateCase states[]={
                        {"feed_missing","Güncelleme bilgisi sunucuda bulunamadı (404).","Update information is missing on the server (404)."},
                        {"signature_missing","Güncelleme imzası sunucuda bulunamadı (404).","Update signature is missing on the server (404)."},
                        {"request_error","Güncelleme sunucusundan geçerli yanıt alınamadı.","Could not obtain a valid response from the update server."},
                        {"verification_error","Güncelleme bilgisi veya imzası geçersiz. Kurulum başlatılmadı.","Update information or signature is invalid. Setup was not launched."},
                        {"current","Uygulama güncel","Up to date"}
                    };
                    for(const auto& item:states){
                        mockUpdates.setStatus(QString::fromLatin1(item.state));
                        const auto expected=QString::fromUtf8(english?item.en:item.tr);
                        if(!waitUntil([&]{return status->property("visible").toBool() &&
                            status->property("text").toString()==expected;})){
                            qCritical()<<"Wrong update notice"<<item.state<<status->property("text");return 11;
                        }
                    }
                    mockUpdates.setStatus(QStringLiteral("idle"));
                    if(!waitUntil([&]{return !status->property("visible").toBool();}))return 11;

                    // Reproduce the owner's update offer opened on top of Settings.
                    // Check real, post-layout geometry at compact and wide widths,
                    // in both languages and in all prompt states. No network or UAC.
                    const int previousWidth=window->width();
                    window->setWidth(repetition==0?420:1200);
                    mockUpdates.setStatus(QStringLiteral("available"));
                    emit mockUpdates.offeredUpdate();
                    QPointer<QObject> prompt=window->findChild<QObject*>(QStringLiteral("updatePrompt"));
                    if(!prompt && window->contentItem())
                        prompt=window->contentItem()->findChild<QObject*>(QStringLiteral("updatePrompt"));
                    if(!prompt || !waitUntil([&]{return prompt->property("opened").toBool();})){
                        qCritical()<<"Update prompt not opened";return 13;
                    }
                    auto* body=qobject_cast<QQuickItem*>(prompt->property("contentItem").value<QObject*>());
                    if(!body){qCritical()<<"Update prompt content missing";return 13;}
                    auto find=[&](const char* name){return visualFind(body,QString::fromLatin1(name));};
                    auto fits=[&](const char* name,bool checkText=false){
                        auto* item=find(name);
                        if(!item || !item->isVisible() || item->width()<=0 || item->height()<=0)return false;
                        const auto r=item->mapRectToItem(body,QRectF(0,0,item->width(),item->height()));
                        if(r.left()<-1 || r.right()>body->width()+1 || r.top()<-1 || r.bottom()>body->height()+1)return false;
                        return !checkText ||
                            (item->property("contentWidth").toDouble()<=item->width()+1 &&
                             item->property("contentHeight").toDouble()<=item->height()+1);
                    };
                    auto geometryFits=[&]{
                        return body->width()>0 && body->width()<=prompt->property("availableWidth").toDouble()+1 &&
                            fits("updateVersionLabel",true) && fits("updateVerificationCaption",true) &&
                            fits("updateActionsRow") && fits("updateLaterButton");
                    };
                    auto* download=find("updateDownloadButton");
                    auto* install=find("updateInstallButton");
                    if(!download || !install || !waitUntil([&]{
                        return geometryFits() && fits("updateDownloadButton") && download->isEnabled() && !install->isVisible();
                    })){
                        qCritical()<<"Update offer layout overflow"<<window->width()<<body->width()<<body->height();return 13;
                    }
                    mockUpdates.setStatus(QStringLiteral("downloading"));
                    if(!waitUntil([&]{return geometryFits() && fits("updateDownloadStatus",true) &&
                        fits("updateDownloadButton") && !download->isEnabled();})){
                        qCritical()<<"Update downloading layout overflow";return 13;
                    }
                    mockUpdates.setStatus(QStringLiteral("error"));
                    if(!waitUntil([&]{return geometryFits() && fits("updateErrorStatus",true);})){
                        qCritical()<<"Update error layout overflow";return 13;
                    }
                    mockUpdates.setStatus(QStringLiteral("downloaded"));
                    if(!waitUntil([&]{return geometryFits() && fits("updateInstallButton") &&
                        install->isEnabled() && !download->isVisible();})){
                        qCritical()<<"Update install layout overflow";return 13;
                    }
                    if(!QMetaObject::invokeMethod(prompt.data(),"close") ||
                        !waitUntil([&]{return prompt.isNull();}))return 13;
                    mockUpdates.setStatus(QStringLiteral("idle"));
                    window->setWidth(previousWidth);
                    qInfo()<<"Update dialog bounded in"<<(english?"EN":"TR")<<"at requested width"<<(repetition==0?420:1200);
                }
                QPointer<QObject> popup(dialog);
                if(!QMetaObject::invokeMethod(dialog,"close"))return 7;
                if(!waitUntil([&]{return fatal || (!loader->property("active").toBool() && !loadedPopup(loader));})){
                    qCritical()<<"Dialog was not released"<<entry.loaderName
                        <<"active"<<loader->property("active")<<"item"<<popup.data();return 7;
                }
                if(fatal)return 8;
            }
        }
        // Open the real account page with synthetic data. Never touch the
        // Windows clipboard or activation service from the GUI fixture.
        for(int width:{420,660}){
            window->setWidth(width);
            auto* loader=window->findChild<QObject*>(QStringLiteral("accountLoader"));
            auto* shortcut=visualFind(window->contentItem(),QStringLiteral("accountShortcut"));
            if(!loader||!shortcut||!waitUntil([&]{return shortcut->width()>=40&&shortcut->height()>=40;})||
               shortcut->property("text").toString()!=(english?QStringLiteral("Account & Subscription"):QStringLiteral("Hesap & Abonelik"))||
               shortcut->property("focusPolicy").toInt()!=Qt::StrongFocus||
               !QMetaObject::invokeMethod(shortcut,"clicked") ||
               !waitUntil([&]{auto* p=loadedPopup(loader);return p&&p->property("opened").toBool();})){
                qCritical()<<"Account dialog did not open";return 14;
            }
            auto* dialog=loadedPopup(loader);
            auto* body=qobject_cast<QQuickItem*>(dialog->property("contentItem").value<QObject*>());
            auto* number=visualFind(body,QStringLiteral("accountNumberLabel"));
            auto* key=visualFind(body,QStringLiteral("accountRecoveryValue"));
            auto* reveal=visualFind(body,QStringLiteral("accountReveal"));
            auto* copy=visualFind(body,QStringLiteral("accountCopyRecovery"));
            auto* status=visualFind(body,QStringLiteral("accountCopyStatus"));
            if(!number||!key||!reveal||!copy||!status||
               !waitUntil([&]{return number->property("text").toString().endsWith(QStringLiteral("0000 1111 2222 3333")) &&
                    key->property("text").toString()==QString(43,QChar(0x2022)) &&
                    copy->isVisible()&&!copy->isEnabled()&&!status->isVisible();})){
                qCritical()<<"Account format or initial masking regression";return 14;
            }
            if(!QMetaObject::invokeMethod(reveal,"clicked") ||
               !waitUntil([&]{return copy->isEnabled()&&key->property("text").toString()==QString(43,QLatin1Char('x'));})){
                qCritical()<<"Recovery reveal regression";return 14;
            }
            const int before=mock.recoveryCopies;
            if(!QMetaObject::invokeMethod(copy,"clicked") ||
               !waitUntil([&]{return mock.recoveryCopies==before+1&&status->isVisible()&&
                  status->property("text").toString()==(english?QStringLiteral("Copied"):QStringLiteral("Kopyalandı"));})){
                qCritical()<<"Recovery copy feedback regression";return 14;
            }
            if(!QMetaObject::invokeMethod(reveal,"clicked") ||
               !waitUntil([&]{return !copy->isEnabled()&&!status->isVisible()&&
                  key->property("text").toString()==QString(43,QChar(0x2022));}) ||
               !QMetaObject::invokeMethod(dialog,"close") ||
               !waitUntil([&]{return !loadedPopup(loader)&&mock.account.isEmpty();})){
                qCritical()<<"Recovery hide or account close regression";return 14;
            }
            if(fatal)return 14;
        }
        mock.pilot=true;
        auto* accountLoader=window->findChild<QObject*>(QStringLiteral("accountLoader"));
        auto* shortcut=visualFind(window->contentItem(),QStringLiteral("accountShortcut"));
        if(!shortcut||!accountLoader||!QMetaObject::invokeMethod(shortcut,"clicked")||
           !waitUntil([&]{return loadedPopup(accountLoader)!=nullptr;}))return 15;
        auto* accountDialog=loadedPopup(accountLoader);
        auto* body=qobject_cast<QQuickItem*>(accountDialog->property("contentItem").value<QObject*>());
        auto* accountNotice=visualFind(body,QStringLiteral("accountOperationNotice"));
        auto* legacyNotice=visualFind(body,QStringLiteral("accountLegacyNotice"));
        auto* migrate=visualFind(body,QStringLiteral("prepareLegacyAccount"));
        if(!accountNotice||!legacyNotice||!migrate||!waitUntil([&]{return accountNotice->isVisible()&&
            accountNotice->property("text").toString().contains(english?QStringLiteral("not configured"):QStringLiteral("tanımlanmamış"));}))return 15;
        mock.account={{"phase",3}};
        emit mock.accountChanged();
        if(!waitUntil([&]{return legacyNotice->isVisible()&&!accountNotice->isVisible()&&!migrate->isVisible();}))return 15;
        mock.account["migrationAllowed"]=true;
        emit mock.accountChanged();
        if(!waitUntil([&]{return !legacyNotice->isVisible()&&migrate->isVisible();}))return 15;
        mock.account={{"phase",7},{"account",QStringLiteral("0000111122223333")}};
        emit mock.accountChanged();
        auto* installedRecovery=visualFind(body,"installedRecoveryButton");
        if(visualFind(body,"loadRecoveryEmail")||!installedRecovery||installedRecovery->isVisible())return 15;
        mock.account["mailAllowed"]=true;
        mock.account["mailKnown"]=true;mock.account["maskedEmail"]=QStringLiteral("p***@e***");
        emit mock.accountChanged();
        if(!waitUntil([&]{auto* label=visualFind(body,"recoveryEmailStatus");return installedRecovery->isVisible()&&label&&label->isVisible()&&
                label->property("text").toString().contains(english?"Recovery email":"Kurtarma e-postası")&&
                  label->property("text").toString().endsWith("p***@e***");}))return 15;
        auto *prompt=body->property("installedRecoveryDialog").value<QObject*>();
        if(!prompt || !QMetaObject::invokeMethod(installedRecovery,"clicked") ||
           !waitUntil([&]{return prompt->property("opened").toBool();})){qCritical()<<"Recovery prompt did not open"<<prompt;return 15;}
        auto *field=qobject_cast<QQuickItem*>(prompt->property("contentItem").value<QObject*>());
        auto *footer=qobject_cast<QQuickItem*>(prompt->property("footer").value<QObject*>());
        auto *accept=visualFind(footer,"recoveryConfirm");
        auto *background=prompt->property("background").value<QObject*>();
        if(!field||!accept||!background||background->property("color").value<QColor>().alpha()!=255||
           accept->property("text").toString()!=(english?"OK":"Tamam")||
           !waitUntil([&]{return field->hasActiveFocus();})){qCritical()<<"Recovery content, language or focus mismatch"<<field<<accept<<background<<window->activeFocusItem();return 15;}
        const QRectF area=field->mapRectToScene(QRectF(0,0,field->width(),field->height()));
        if(area.width()<120||!QRectF(0,0,window->width(),window->height()).contains(area)){qCritical()<<"Recovery field outside window"<<area;return 15;}
        for(const auto* invalid:{"broken@", "ab..c@example.org", "a@-bad.example", "a@b..example"}){
            field->setProperty("text",invalid);
            if(accept->isEnabled()){qCritical()<<"Invalid synthetic email accepted";return 15;}
        }
        field->setProperty("text","test+one@Example.org");
        if(!accept->isEnabled()||!QMetaObject::invokeMethod(prompt,"reject")||
           !waitUntil([&]{return !prompt->property("visible").toBool()&&field->property("text").toString().isEmpty();})){qCritical()<<"Recovery form did not accept valid syntax or clear on cancel";return 15;}
        if(!QMetaObject::invokeMethod(accountDialog,"close")||
           !waitUntil([&]{return !loadedPopup(accountLoader)&&mock.account.isEmpty();}))return 15;
        window->hide();
        if(fatal)return 8;
    }
    qInfo()<<"Main window and lazy dialogs created in Turkish and English; all SVGs decoded.";
    return 0;
}
#include "windows_ui_smoke.moc"

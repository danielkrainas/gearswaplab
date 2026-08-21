import type * as BlocklyType from 'blockly'

import { BRANCH, OPTION } from './blocks'

/**
 * The renderer, which is Zelos with two more notches.
 *
 * Zelos already draws a value connection from what it accepts — that is what
 * makes a condition a hexagon and the hole it goes in hexagonal — but every
 * stacking connection it draws is the same rounded bump, whatever the block on
 * either end of it is. Gear stacks that way, and so do the two lists that are
 * not gear at all: the branches of a mode switch, and the options of a choose.
 * Drawn identically, a mode switch reads as a block with somewhere to put
 * gear, and the "when it is" block it actually wants is something the reader
 * has to already know about.
 *
 * So the notch says which of the three it is. Gear keeps the bump. A branch is
 * a point, an option is a tab, and neither of them looks like anywhere gear
 * goes — you can see what a socket wants before you drag anything at it, and
 * see that the thing in your hand does not belong there.
 */
export const RENDERER = 'gearswaplab'

/** An SVG path fragment: a relative line to a point. */
function line(x: number, y: number): string {
  return ` l ${x},${y}`
}

/**
 * A notch drawn as a point: the two sides run straight to the bottom and back.
 *
 * `dir` mirrors the path, because the same notch is drawn left to right along
 * the top of a block and right to left along the inside of the socket that
 * holds it.
 */
function pointedNotch(width: number, height: number): (dir: number) => string {
  return (dir) => line((dir * width) / 2, height) + line((dir * width) / 2, -height)
}

/** A notch drawn as a tab: sloped shoulders and a flat bottom. */
function taggedNotch(width: number, height: number): (dir: number) => string {
  const shoulder = width / 4
  return (dir) =>
    line(dir * shoulder, height) +
    ` h ${dir * (width - 2 * shoulder)}` +
    line(dir * shoulder, -height)
}

/**
 * Registers the renderer, once. The blocks are defined against a Blockly that
 * only exists in the browser, and so is this.
 */
export function registerRenderer(Blockly: typeof BlocklyType) {
  if (Blockly.registry.hasItem(Blockly.registry.Type.RENDERER, RENDERER)) {
    return
  }

  class Constants extends Blockly.zelos.ConstantProvider {
    /** Kept beside Zelos's own NOTCH, which still draws everything else. */
    BRANCH_NOTCH!: ReturnType<Constants['makeNotch']>
    OPTION_NOTCH!: ReturnType<Constants['makeNotch']>

    override init() {
      super.init()
      this.BRANCH_NOTCH = this.notch(pointedNotch(this.NOTCH_WIDTH, this.NOTCH_HEIGHT))
      this.OPTION_NOTCH = this.notch(taggedNotch(this.NOTCH_WIDTH, this.NOTCH_HEIGHT))
    }

    /**
     * A notch of the standard size drawn a different way. The size is the
     * standard one because it is what the rest of the block was measured
     * against; only the line between its ends is ours.
     */
    private notch(path: (dir: number) => string) {
      return {
        type: this.SHAPES.NOTCH,
        width: this.NOTCH_WIDTH,
        height: this.NOTCH_HEIGHT,
        pathLeft: path(1),
        pathRight: path(-1),
      }
    }

    override shapeFor(connection: BlocklyType.RenderedConnection) {
      if (
        connection.type === Blockly.ConnectionType.PREVIOUS_STATEMENT ||
        connection.type === Blockly.ConnectionType.NEXT_STATEMENT
      ) {
        // A socket says what it accepts; a block that is already in one says
        // nothing, so its neighbour is asked instead — the way Zelos reads a
        // value connection.
        const check = connection.getCheck() ?? connection.targetConnection?.getCheck()
        if (check?.includes(BRANCH)) {
          return this.BRANCH_NOTCH
        }
        if (check?.includes(OPTION)) {
          return this.OPTION_NOTCH
        }
      }
      return super.shapeFor(connection)
    }
  }

  class Renderer extends Blockly.zelos.Renderer {
    protected override makeConstants_() {
      return new Constants()
    }
  }

  Blockly.blockRendering.register(RENDERER, Renderer)
}
